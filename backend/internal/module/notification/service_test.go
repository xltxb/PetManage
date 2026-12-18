package notification

import (
	"errors"
	"strings"
	"testing"
	"time"

	"pawprint/backend/internal/pkg/apperr"
)

type mockRepo struct {
	logs []NotificationLog
	// templates holds platform defaults keyed by "code:channel".
	templates map[string]*NotificationTemplate
	// tenantTemplates holds tenant overrides keyed by tenant, then "code:channel".
	tenantTemplates map[int64]map[string]*NotificationTemplate
	// customers maps customer ID to its tenant.
	customers map[int64]int64
	duePets   []VaccineDuePet
	visits    []VisitDue
	nextID    int64
	// templateTenants records the tenant of every FindTemplate call.
	templateTenants []int64
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		logs:            make([]NotificationLog, 0),
		templates:       make(map[string]*NotificationTemplate),
		tenantTemplates: make(map[int64]map[string]*NotificationTemplate),
		customers:       map[int64]int64{1: 1, 100: 1},
		nextID:          1,
	}
}

func (m *mockRepo) CreateLog(log *NotificationLog) error {
	log.ID = m.nextID
	m.nextID++
	m.logs = append(m.logs, *log)
	return nil
}
func (m *mockRepo) FindTemplate(tenantID int64, code, channel string) (*NotificationTemplate, error) {
	m.templateTenants = append(m.templateTenants, tenantID)
	if t, ok := m.tenantTemplates[tenantID][code+":"+channel]; ok {
		return t, nil
	}
	t, ok := m.templates[code+":"+channel]
	if !ok {
		return nil, nil
	}
	return t, nil
}
func (m *mockRepo) CustomerExists(tenantID, customerID int64) (bool, error) {
	owner, ok := m.customers[customerID]
	return ok && owner == tenantID, nil
}
func (m *mockRepo) FindPendingLogs(limit int) ([]NotificationLog, error) { return nil, nil }
func (m *mockRepo) FindVaccineDue(now time.Time, loc *time.Location, limit int) ([]VaccineDuePet, error) {
	return m.duePets, nil
}

func (m *mockRepo) FindVisitsDue(now time.Time, limit int) ([]VisitDue, error) {
	return m.visits, nil
}

func TestSendInApp(t *testing.T) {
	repo := newMockRepo()
	repo.templates["appointment_confirmed:inapp"] = &NotificationTemplate{
		Code: "appointment_confirmed", Channel: "inapp",
		Title: "预约成功", Content: "您在{storeName}的预约已确认：{serviceName} {time}",
	}
	svc := NewService(repo)

	err := svc.Send(SendRequest{
		TenantID:     1,
		StoreID:      1,
		CustomerID:   1,
		TemplateCode: "appointment_confirmed",
		Channel:      "inapp",
		Payload:      map[string]string{"storeName": "旗舰店", "serviceName": "全套SPA", "time": "10:00"},
	})
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}
	if len(repo.logs) != 1 {
		t.Fatalf("logs count = %d, want 1", len(repo.logs))
	}
	log := repo.logs[0]
	if log.Channel != "inapp" {
		t.Errorf("channel = %q, want inapp", log.Channel)
	}
	if log.Status != "sent" {
		t.Errorf("status = %q, want sent (inapp always sends)", log.Status)
	}
	if log.TenantID != 1 {
		t.Errorf("tenant = %d, want 1", log.TenantID)
	}
}

func TestSendRequiresTenant(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)

	err := svc.Send(SendRequest{StoreID: 1, TemplateCode: "x", Channel: ChannelInApp})
	if err == nil {
		t.Fatal("Send without TenantID should fail")
	}
	if len(repo.logs) != 0 {
		t.Fatalf("no log should be written, got %d", len(repo.logs))
	}
}

func TestSendRejectsOtherTenantCustomerAsNotFound(t *testing.T) {
	repo := newMockRepo()
	repo.customers[500] = 2
	svc := NewService(repo)

	errOther := svc.Send(SendRequest{TenantID: 1, StoreID: 1, CustomerID: 500, TemplateCode: "x", Channel: ChannelInApp})
	errMissing := svc.Send(SendRequest{TenantID: 1, StoreID: 1, CustomerID: 999, TemplateCode: "x", Channel: ChannelInApp})

	var a, b *apperr.AppError
	if !errors.As(errOther, &a) || !errors.As(errMissing, &b) {
		t.Fatalf("errors = %v / %v, want AppErrors", errOther, errMissing)
	}
	if a.Code != b.Code || a.Message != b.Message {
		t.Fatalf("other tenant's customer (%v) must look like a missing one (%v)", a, b)
	}
	if len(repo.logs) != 0 {
		t.Fatalf("no log should be written, got %d", len(repo.logs))
	}
}

func TestSendLooksUpTemplateForRequestTenant(t *testing.T) {
	repo := newMockRepo()
	repo.customers[300] = 2
	svc := NewService(repo)

	if err := svc.Send(SendRequest{TenantID: 2, StoreID: 5, CustomerID: 300, TemplateCode: "visit_reminder", Channel: ChannelInApp}); err != nil {
		t.Fatalf("Send error = %v", err)
	}
	if len(repo.templateTenants) != 1 || repo.templateTenants[0] != 2 {
		t.Fatalf("FindTemplate tenants = %v, want [2]", repo.templateTenants)
	}
}

func TestScanVaccineDueKeepsEachRecordsTenant(t *testing.T) {
	repo := newMockRepo()
	repo.customers[300] = 2
	due := time.Now().UTC().Add(3 * 24 * time.Hour)
	repo.duePets = []VaccineDuePet{
		{TenantID: 1, StoreID: 1, CustomerID: 100, PetID: 200, PetName: "布丁", DueAt: due},
		{TenantID: 2, StoreID: 5, CustomerID: 300, PetID: 400, PetName: "豆豆", DueAt: due},
	}
	svc := NewService(repo)

	count, err := svc.ScanVaccineDue(time.Now().UTC())
	if err != nil {
		t.Fatalf("ScanVaccineDue error = %v", err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
	if len(repo.logs) != 4 {
		t.Fatalf("logs = %d, want 4", len(repo.logs))
	}
	for _, log := range repo.logs {
		want := map[int64]int64{100: 1, 300: 2}[*log.CustomerID]
		if log.TenantID != want {
			t.Fatalf("log for customer %d has tenant %d, want %d", *log.CustomerID, log.TenantID, want)
		}
	}
}

func TestSendSMSDisabled(t *testing.T) {
	repo := newMockRepo()
	repo.templates["visit_reminder:sms"] = &NotificationTemplate{
		Code: "visit_reminder", Channel: "sms",
		Title: "", Content: "【爪迹】提醒：{petName}的预约将于{time}开始",
	}
	svc := NewService(repo)
	svc.smsEnabled = false

	err := svc.Send(SendRequest{
		TenantID: 1, StoreID: 1, TemplateCode: "visit_reminder", Channel: "sms",
	})
	if err != nil {
		t.Fatalf("Send() error: %v", err)
	}
	log := repo.logs[0]
	if log.Status != "skipped" {
		t.Errorf("status = %q, want skipped (sms disabled)", log.Status)
	}
}

func TestScanVaccineDueCreatesSkippedSMSWhenDisabled(t *testing.T) {
	repo := newMockRepo()
	repo.duePets = []VaccineDuePet{{
		TenantID:   1,
		StoreID:    1,
		CustomerID: 100,
		PetID:      200,
		PetName:    "布丁",
		DueAt:      time.Now().UTC().Add(7 * 24 * time.Hour),
	}}
	repo.templates["vaccine_due:sms"] = &NotificationTemplate{
		Code: "vaccine_due", Channel: "sms", Content: "【爪迹】{petName}疫苗即将到期：{dueAt}",
	}
	svc := NewService(repo)
	svc.SetFeatureFlags(false, false)

	count, err := svc.ScanVaccineDue(time.Now().UTC())
	if err != nil {
		t.Fatalf("ScanVaccineDue error = %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	if len(repo.logs) != 2 {
		t.Fatalf("logs count = %d, want 2", len(repo.logs))
	}
	var foundSMS bool
	for _, log := range repo.logs {
		if log.TemplateCode == "vaccine_due" && log.Channel == ChannelSMS {
			foundSMS = true
			if log.Status != StatusSkipped {
				t.Fatalf("sms log status = %q, want %q", log.Status, StatusSkipped)
			}
		}
	}
	if !foundSMS {
		t.Fatalf("sms vaccine_due log not found in %#v", repo.logs)
	}
}

func TestScanVaccineDueSendsWechatWhenEnabled(t *testing.T) {
	repo := newMockRepo()
	repo.duePets = []VaccineDuePet{{
		TenantID:   1,
		StoreID:    1,
		CustomerID: 100,
		PetID:      200,
		PetName:    "布丁",
		DueAt:      time.Now().UTC().Add(7 * 24 * time.Hour),
	}}
	repo.templates["vaccine_due:sms"] = &NotificationTemplate{
		Code: "vaccine_due", Channel: "sms", Content: "【爪迹】{petName}疫苗即将到期：{dueAt}",
	}
	repo.templates["vaccine_due:wechat_mp"] = &NotificationTemplate{
		Code: "vaccine_due", Channel: "wechat_mp", Content: "{petName}疫苗即将到期：{dueAt}",
	}
	svc := NewService(repo)
	svc.SetFeatureFlags(false, true)

	count, err := svc.ScanVaccineDue(time.Now().UTC())
	if err != nil {
		t.Fatalf("ScanVaccineDue error = %v", err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	var foundWechat bool
	for _, log := range repo.logs {
		if log.TemplateCode == "vaccine_due" && log.Channel == ChannelWechatMp {
			foundWechat = true
			// Queued for the Deliverer, which sends WeChat messages.
			if log.Status != StatusPending || log.SentAt != nil {
				t.Fatalf("wechat log status = %q (sent_at %v), want %q", log.Status, log.SentAt, StatusPending)
			}
		}
	}
	if !foundWechat {
		t.Fatalf("wechat_mp vaccine_due log not found in %#v", repo.logs)
	}
}

func TestTemplateRendering(t *testing.T) {
	template := "您在{storeName}的预约已确认：{serviceName} {time}"
	payload := map[string]string{
		"storeName":   "旗舰店",
		"serviceName": "全套SPA",
		"time":        "10:00",
	}
	result := RenderTemplate(template, payload)
	expected := "您在旗舰店的预约已确认：全套SPA 10:00"
	if result != expected {
		t.Errorf("RenderTemplate = %q, want %q", result, expected)
	}
}

type fakeChannels map[int64]map[string]bool

func (f fakeChannels) Configured(tenantID int64, kind string) bool { return f[tenantID][kind] }

func TestChannelNeedsTenantsOwnAccount(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	svc.SetFeatureFlags(true, true)
	svc.SetChannelConfig(fakeChannels{1: {"sms": true}})

	for _, req := range []SendRequest{
		{TenantID: 1, TemplateCode: "x", Channel: ChannelSMS},      // configured: sent
		{TenantID: 1, TemplateCode: "x", Channel: ChannelWechatMp}, // not configured: skipped
		{TenantID: 2, TemplateCode: "x", Channel: ChannelSMS},      // another tenant's account doesn't count
		{TenantID: 2, TemplateCode: "x", Channel: ChannelInApp},    // in-app needs no account
	} {
		if err := svc.Send(req); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{StatusSent, StatusSkipped, StatusSkipped, StatusSent}
	for i, log := range repo.logs {
		if log.Status != want[i] {
			t.Errorf("send %d (%s tenant %d): status %q, want %q", i, log.Channel, log.TenantID, log.Status, want[i])
		}
	}

	svc.SetFeatureFlags(false, false)
	_ = svc.Send(SendRequest{TenantID: 1, TemplateCode: "x", Channel: ChannelSMS})
	if got := repo.logs[len(repo.logs)-1].Status; got != StatusSkipped {
		t.Fatalf("SMS with the feature flag off: %q, want skipped", got)
	}
}

func TestScanVisitRemindersSendsEachOnBothChannels(t *testing.T) {
	repo := newMockRepo()
	repo.customers[300] = 2
	start := time.Date(2031, 3, 5, 2, 0, 0, 0, time.UTC) // 10:00 in Beijing, a Wednesday
	repo.visits = []VisitDue{
		{TenantID: 1, StoreID: 1, CustomerID: 100, AppointmentID: 9, ScheduledStart: start,
			PetName: "布丁", StoreName: "旗舰店", ServiceName: "洗护"},
		{TenantID: 2, StoreID: 5, CustomerID: 300, AppointmentID: 10, ScheduledStart: start},
	}
	svc := NewService(repo)

	count, err := svc.ScanVisitReminders(time.Now())
	if err != nil || count != 2 || len(repo.logs) != 4 {
		t.Fatalf("count %d, logs %d, err %v", count, len(repo.logs), err)
	}
	first := repo.logs[0]
	if first.TemplateCode != "visit_reminder" || first.TenantID != 1 || first.Channel != ChannelSMS || repo.logs[1].Channel != ChannelWechatMp {
		t.Fatalf("first logs: %+v %+v", first, repo.logs[1])
	}
	for _, want := range []string{`"appointment_id":"9"`, `"time":"3月5日 周三 10:00"`, `"petName":"布丁"`, `"storeName":"旗舰店"`} {
		if !strings.Contains(first.Payload, want) {
			t.Errorf("payload %s lacks %s", first.Payload, want)
		}
	}
	if repo.logs[2].TenantID != 2 {
		t.Fatalf("second reminder under tenant %d", repo.logs[2].TenantID)
	}
}

func TestVaccinePayloadNamesTheRecord(t *testing.T) {
	p := vaccineDuePayload(VaccineDuePet{RecordID: 42, PetID: 7, PetName: "豆豆", Vaccine: "狂犬疫苗",
		DueAt: time.Date(2031, 4, 1, 0, 0, 0, 0, time.UTC)})
	if p["health_record_id"] != "42" || p["vaccineName"] != "狂犬疫苗" || p["dueDate"] != "2031-04-01" {
		t.Fatalf("payload %v", p)
	}
}
