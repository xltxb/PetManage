package appointment

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/notification"
	"pawprint/backend/internal/pkg/apperr"
)

type petRef struct{ tenant, owner int64 }
type stationRef struct{ tenant, store int64 }

// mockRepo implements Repository for testing. Every record carries a tenant
// and lookups honour it like the SQL does.
type mockRepo struct {
	appointments   map[int64]*Appointment
	nextID         int64
	conflictExists bool
	checkedEnd     time.Time
	offerings      map[int64]ServiceOffering
	offeringTenant map[int64]int64 // offering ID -> tenant (all in store 1)
	customers      map[int64]int64 // customer ID -> tenant
	staff          map[int64]int64 // user ID -> tenant
	petOwners      map[int64]petRef
	stations       map[int64]stationRef
	createdItems   []AppointmentItem
	findErr        error
	createErr      error
	updateErr      error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		appointments:   make(map[int64]*Appointment),
		nextID:         1,
		offerings:      map[int64]ServiceOffering{1: {ID: 1, Name: "全套SPA·小型犬", Price: 26800, DurationMin: 90}},
		offeringTenant: map[int64]int64{1: 1},
		customers:      map[int64]int64{1: 1, 100: 1},
		staff:          map[int64]int64{4: 1},
		petOwners:      map[int64]petRef{1: {1, 1}, 200: {1, 100}},
		stations:       map[int64]stationRef{1: {1, 1}, 3: {1, 1}, 10: {1, 1}},
	}
}

func (m *mockRepo) FindByID(tenantID, id int64) (*Appointment, error) {
	a, ok := m.appointments[id]
	if !ok || a.TenantID != tenantID {
		return nil, gorm.ErrRecordNotFound
	}
	return a, m.findErr
}

func (m *mockRepo) FindByIDWithStore(tenantID, id, storeID int64) (*Appointment, error) {
	a, ok := m.appointments[id]
	if !ok || a.TenantID != tenantID || a.StoreID != storeID {
		return nil, gorm.ErrRecordNotFound
	}
	return a, m.findErr
}

func (m *mockRepo) CheckResourceConflict(tenantID, storeID, stationID int64, start, end time.Time, excludeID int64) (bool, error) {
	m.checkedEnd = end
	return m.conflictExists, nil
}

func (m *mockRepo) ListStationBookings(tenantID, storeID, stationID int64, start, end time.Time) ([]Appointment, error) {
	var list []Appointment
	for _, a := range m.appointments {
		if a.TenantID != tenantID || a.StoreID != storeID || a.StationID == nil || *a.StationID != stationID {
			continue
		}
		if a.Status == StatusCancelled || a.Status == StatusNoShow || a.Status == StatusCompleted {
			continue
		}
		if a.ScheduledStart.Before(end) && a.ScheduledEnd.After(start) {
			list = append(list, *a)
		}
	}
	return list, nil
}

func (m *mockRepo) ListServiceOfferings(tenantID, storeID int64) ([]ServiceOffering, error) {
	var list []ServiceOffering
	for id, o := range m.offerings {
		if m.offeringTenant[id] == tenantID && storeID == 1 {
			list = append(list, o)
		}
	}
	return list, nil
}
func (m *mockRepo) FindServiceOffering(tenantID, id, storeID int64) (*ServiceOffering, error) {
	o, ok := m.offerings[id]
	if !ok || m.offeringTenant[id] != tenantID || storeID != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return &o, nil
}
func (m *mockRepo) ListStations(tenantID, storeID int64) ([]Station, error) {
	var list []Station
	for id, ref := range m.stations {
		if ref.tenant == tenantID && ref.store == storeID {
			list = append(list, Station{ID: id, Name: "美容A位", Type: "beauty"})
		}
	}
	return list, nil
}
func (m *mockRepo) StationExists(tenantID, storeID, stationID int64) (bool, error) {
	ref, ok := m.stations[stationID]
	return ok && ref.tenant == tenantID && ref.store == storeID, nil
}
func (m *mockRepo) CustomerExists(tenantID, customerID int64) (bool, error) {
	t, ok := m.customers[customerID]
	return ok && t == tenantID, nil
}
func (m *mockRepo) StaffExists(tenantID, userID int64) (bool, error) {
	t, ok := m.staff[userID]
	return ok && t == tenantID, nil
}
func (m *mockRepo) FindPetOwnerID(tenantID, petID int64) (int64, error) {
	ref, ok := m.petOwners[petID]
	if !ok || ref.tenant != tenantID {
		return 0, gorm.ErrRecordNotFound
	}
	return ref.owner, nil
}
func (m *mockRepo) FindItemsFor(tenantID int64, ids []int64) ([]AppointmentItem, error) {
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []AppointmentItem
	for _, it := range m.createdItems {
		if want[it.AppointmentID] && it.TenantID == tenantID {
			out = append(out, it)
		}
	}
	return out, nil
}
func (m *mockRepo) PetNames(tenantID int64, ids []int64) (map[int64]string, error) {
	return pickNames(map[int64]string{1: "布丁"}, ids, func(id int64) bool {
		ref, ok := m.petOwners[id]
		return ok && ref.tenant == tenantID
	}), nil
}
func (m *mockRepo) CustomerNames(tenantID int64, ids []int64) (map[int64]string, error) {
	return pickNames(map[int64]string{1: "王梓萱"}, ids, func(id int64) bool {
		return m.customers[id] == tenantID
	}), nil
}
func pickNames(all map[int64]string, ids []int64, inTenant func(int64) bool) map[int64]string {
	out := map[int64]string{}
	for _, id := range ids {
		if name, ok := all[id]; ok && inTenant(id) {
			out[id] = name
		}
	}
	return out
}
func (m *mockRepo) LockStation(tenantID, storeID, stationID int64) error {
	if ok, _ := m.StationExists(tenantID, storeID, stationID); !ok {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (m *mockRepo) WithTx(fn func(Repository) error) error { return fn(m) }

func (m *mockRepo) Create(tenantID int64, a *Appointment) error {
	if m.createErr != nil {
		return m.createErr
	}
	a.TenantID = tenantID
	a.ID = m.nextID
	m.nextID++
	m.appointments[a.ID] = a
	return nil
}

func (m *mockRepo) Update(tenantID int64, a *Appointment) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	if old, ok := m.appointments[a.ID]; !ok || old.TenantID != tenantID {
		return gorm.ErrRecordNotFound
	}
	m.appointments[a.ID] = a
	return nil
}

func (m *mockRepo) CreateItems(tenantID int64, items []AppointmentItem) error {
	for i := range items {
		items[i].TenantID = tenantID
	}
	m.createdItems = append(m.createdItems, items...)
	return nil
}
func (m *mockRepo) FindItems(tenantID, appointmentID int64) ([]AppointmentItem, error) {
	return nil, nil
}
func (m *mockRepo) ListByStore(tenantID, storeID int64, status string, start, end time.Time, page, pageSize int) ([]Appointment, int64, error) {
	var list []Appointment
	for _, a := range m.appointments {
		if a.TenantID != tenantID || (storeID > 0 && a.StoreID != storeID) {
			continue
		}
		if status != "" && a.Status != status {
			continue
		}
		if !start.IsZero() && a.ScheduledStart.Before(start) {
			continue
		}
		if !end.IsZero() && !a.ScheduledStart.Before(end) {
			continue
		}
		list = append(list, *a)
	}
	return list, int64(len(list)), nil
}

type fakeNotifier struct {
	sent []notification.SendRequest
}

func (f *fakeNotifier) Send(req notification.SendRequest) error {
	f.sent = append(f.sent, req)
	return nil
}

type fakeSettingsProvider struct {
	settings map[string]interface{}
	err      error
}

func (f fakeSettingsProvider) GetAll(tenantID, storeID int64) (map[string]interface{}, error) {
	return f.settings, f.err
}

// --- State Machine Tests ---

func TestStateMachineValidTransitions(t *testing.T) {
	tests := []struct {
		from   string
		action string
		valid  bool
	}{
		{"pending", "arrive", true},
		{"pending", "cancel", true},
		{"pending", "no_show", true},
		{"arrived", "start", true},
		{"arrived", "cancel", true},
		{"in_progress", "complete", true},
		// Invalid transitions
		{"pending", "complete", false},
		{"completed", "cancel", false},
		{"cancelled", "arrive", false},
		{"no_show", "arrive", false},
		{"in_progress", "cancel", false},
	}

	for _, tt := range tests {
		t.Run(tt.from+"->"+tt.action, func(t *testing.T) {
			got := IsValidTransition(tt.from, tt.action)
			if got != tt.valid {
				t.Errorf("IsValidTransition(%s, %s) = %v, want %v", tt.from, tt.action, got, tt.valid)
			}
		})
	}
}

func TestTransitionArrive(t *testing.T) {
	repo := newMockRepo()
	now := time.Now()
	repo.appointments[1] = &Appointment{
		ID: 1, TenantID: 1, StoreID: 1, Status: "pending",
		ScheduledStart: now.Add(time.Hour),
	}
	svc := NewService(repo)

	err := svc.Transition(1, 1, 1, "arrive")
	if err != nil {
		t.Fatalf("Transition arrive error: %v", err)
	}
	if repo.appointments[1].Status != "arrived" {
		t.Errorf("Status = %q, want arrived", repo.appointments[1].Status)
	}
}

func TestTransitionInvalid(t *testing.T) {
	repo := newMockRepo()
	repo.appointments[1] = &Appointment{ID: 1, TenantID: 1, StoreID: 1, Status: "pending"}
	svc := NewService(repo)

	err := svc.Transition(1, 1, 1, "complete")
	if err == nil {
		t.Fatal("expected error for invalid transition")
	}
}

func TestTransitionCompleteFlow(t *testing.T) {
	repo := newMockRepo()
	repo.appointments[1] = &Appointment{ID: 1, TenantID: 1, StoreID: 1, Status: "pending"}
	svc := NewService(repo)

	steps := []string{"arrive", "start", "complete"}
	for _, step := range steps {
		if err := svc.Transition(1, 1, 1, step); err != nil {
			t.Fatalf("Transition %s error: %v", step, err)
		}
	}
	if repo.appointments[1].Status != "completed" {
		t.Errorf("final Status = %q, want completed", repo.appointments[1].Status)
	}
}

// --- Creation Tests ---

func TestCreateAppointment(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)

	start := time.Now().Add(2 * time.Hour)
	end := start.Add(90 * time.Minute)

	req := CreateAppointmentRequest{
		StoreID:        1,
		CustomerID:     1,
		PetID:          1,
		ScheduledStart: start,
		ScheduledEnd:   end,
		StationID:      1,
		StaffUserID:    4,
		TotalAmount:    26800,
		Items: []CreateAppointmentItem{
			{ServiceOfferingID: 1, ServiceName: "全套SPA·小型犬", Price: 26800, DurationMin: 90, StationID: 1},
		},
		CreatedBy: 3,
	}

	a, err := svc.Create(1, req)
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if a.Status != "pending" {
		t.Errorf("Status = %q, want pending", a.Status)
	}
	if a.TotalAmount != 26800 {
		t.Errorf("TotalAmount = %d, want 26800", a.TotalAmount)
	}
}

func TestCreateAppointmentSendsConfirmationNotification(t *testing.T) {
	repo := newMockRepo()
	notifier := &fakeNotifier{}
	svc := NewService(repo, WithNotifier(notifier))
	start := time.Date(2026, 6, 3, 10, 0, 0, 0, time.UTC)

	appt, err := svc.Create(1, CreateAppointmentRequest{
		StoreID:        1,
		CustomerID:     100,
		PetID:          200,
		StationID:      10,
		ScheduledStart: start,
		Items: []CreateAppointmentItem{
			{ServiceOfferingID: 1, ServiceName: "全套SPA", Price: 26800, DurationMin: 90},
		},
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if appt.ScheduledEnd.Sub(start) != 90*time.Minute {
		t.Fatalf("scheduled end = %s, want 90m after start", appt.ScheduledEnd)
	}
	// In-app (the mini-program's 消息) and WeChat.
	if len(notifier.sent) != 2 || notifier.sent[0].TemplateCode != "appointment_confirmed" ||
		notifier.sent[0].Channel != "inapp" || notifier.sent[1].Channel != "wechat_mp" {
		t.Fatalf("sent notifications = %#v", notifier.sent)
	}
}

func TestGetWeekScheduleGroupsStationAppointments(t *testing.T) {
	repo := newMockRepo()
	weekStart := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	stationSeven := int64(7)
	stationEight := int64(8)
	repo.stations[stationSeven] = stationRef{1, 1}
	repo.stations[stationEight] = stationRef{1, 1}
	repo.appointments[1] = &Appointment{
		ID: 1, TenantID: 1, StoreID: 1, Status: StatusPending, StationID: &stationSeven,
		ScheduledStart: weekStart.Add(10 * time.Hour), ScheduledEnd: weekStart.Add(11 * time.Hour),
	}
	repo.appointments[2] = &Appointment{
		ID: 2, TenantID: 1, StoreID: 1, Status: StatusArrived, StationID: &stationSeven,
		ScheduledStart: weekStart.AddDate(0, 0, 2).Add(14 * time.Hour), ScheduledEnd: weekStart.AddDate(0, 0, 2).Add(15 * time.Hour),
	}
	repo.appointments[3] = &Appointment{
		ID: 3, TenantID: 1, StoreID: 1, Status: StatusPending, StationID: &stationEight,
		ScheduledStart: weekStart.Add(12 * time.Hour), ScheduledEnd: weekStart.Add(13 * time.Hour),
	}

	svc := NewService(repo)
	schedule, err := svc.GetWeekSchedule(1, 1, stationSeven, weekStart)
	if err != nil {
		t.Fatalf("GetWeekSchedule error = %v", err)
	}
	if schedule.StationID != stationSeven {
		t.Fatalf("station id = %d, want %d", schedule.StationID, stationSeven)
	}
	if len(schedule.Days) != 7 {
		t.Fatalf("days = %d, want 7", len(schedule.Days))
	}
	if got := len(schedule.Days[0].Appointments); got != 1 {
		t.Fatalf("day 0 appointments = %d, want 1", got)
	}
	if schedule.Days[0].Appointments[0].ID != 1 {
		t.Fatalf("day 0 appointment id = %d, want 1", schedule.Days[0].Appointments[0].ID)
	}
	if got := len(schedule.Days[2].Appointments); got != 1 {
		t.Fatalf("day 2 appointments = %d, want 1", got)
	}
	if schedule.Days[2].Appointments[0].ID != 2 {
		t.Fatalf("day 2 appointment id = %d, want 2", schedule.Days[2].Appointments[0].ID)
	}
}

func TestCreateAppointmentResourceConflict(t *testing.T) {
	repo := newMockRepo()
	repo.conflictExists = true
	svc := NewService(repo)

	start := time.Now().Add(2 * time.Hour)
	req := CreateAppointmentRequest{
		StoreID:        1,
		StationID:      1,
		ScheduledStart: start,
		ScheduledEnd:   start.Add(time.Hour),
		Items:          []CreateAppointmentItem{},
	}

	_, err := svc.Create(1, req)
	if err == nil {
		t.Fatal("expected resource conflict error")
	}
	if ae, ok := err.(interface{ CodeVal() int }); ok {
		_ = ae
	}
}

func TestCalculateTotalAmount(t *testing.T) {
	svc := NewService(newMockRepo())
	items := []CreateAppointmentItem{
		{Price: 26800, DurationMin: 90},
		{Price: 8800, DurationMin: 45},
	}
	amount, duration := svc.CalculateTotals(items)
	if amount != 35600 {
		t.Errorf("amount = %d, want 35600", amount)
	}
	if duration != 135 {
		t.Errorf("duration = %d, want 135", duration)
	}
}

func TestGetAvailableSlotsUsesConfiguredBusinessHours(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{
			"store.business_hours": map[string]interface{}{"open": "10:00", "close": "12:00"},
		},
	}))

	slots, err := svc.GetAvailableSlots(1, 1, 1, time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetAvailableSlots error = %v", err)
	}

	want := []string{"10:00-10:30", "10:30-11:00", "11:00-11:30", "11:30-12:00"}
	if len(slots) != len(want) {
		t.Fatalf("slots = %#v, want %#v", slots, want)
	}
	for i := range want {
		if slots[i] != want[i] {
			t.Fatalf("slots = %#v, want %#v", slots, want)
		}
	}
}

func TestCreateChecksConflictWithEndComputedFromItems(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	start := time.Date(2026, 6, 3, 2, 30, 0, 0, time.UTC)

	_, err := svc.Create(1, CreateAppointmentRequest{
		StoreID: 1, StationID: 3, ScheduledStart: start,
		Items: []CreateAppointmentItem{{ServiceName: "洗护", Price: 8800, DurationMin: 60}},
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if want := start.Add(time.Hour); !repo.checkedEnd.Equal(want) {
		t.Fatalf("conflict checked with end %v, want %v", repo.checkedEnd, want)
	}
}

func TestCreateRejectsInvalidTimeRange(t *testing.T) {
	start := time.Date(2026, 6, 3, 2, 30, 0, 0, time.UTC)
	cases := map[string]CreateAppointmentRequest{
		"no end, no duration": {StoreID: 1, ScheduledStart: start},
		"end before start":    {StoreID: 1, ScheduledStart: start, ScheduledEnd: start.Add(-time.Hour)},
		"no start":            {StoreID: 1, Items: []CreateAppointmentItem{{DurationMin: 30}}},
	}
	for name, req := range cases {
		repo := newMockRepo()
		if _, err := NewService(repo).Create(1, req); err == nil {
			t.Fatalf("%s: Create should fail", name)
		}
		if len(repo.appointments) != 0 {
			t.Fatalf("%s: appointment created", name)
		}
	}
}

func TestGetAvailableSlotsIgnoresReleasedBookings(t *testing.T) {
	repo := newMockRepo()
	loc, _ := time.LoadLocation("Asia/Shanghai")
	station := int64(1)
	at := func(h, m int) time.Time { return time.Date(2026, 6, 3, h, m, 0, 0, loc) }
	for i, st := range []string{StatusCancelled, StatusNoShow} {
		repo.appointments[int64(i+1)] = &Appointment{ID: int64(i + 1), TenantID: 1, StoreID: 1, StationID: &station, Status: st,
			ScheduledStart: at(10, 0), ScheduledEnd: at(10, 30)}
	}
	repo.appointments[3] = &Appointment{ID: 3, TenantID: 1, StoreID: 1, StationID: &station, Status: StatusPending,
		ScheduledStart: at(11, 0), ScheduledEnd: at(11, 30)}
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{
			"store.business_hours": map[string]interface{}{"open": "10:00", "close": "12:00"},
		},
	}))

	slots, err := svc.GetAvailableSlots(1, 1, station, time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetAvailableSlots error = %v", err)
	}
	want := []string{"10:00-10:30", "10:30-11:00", "11:30-12:00"}
	if fmt.Sprint(slots) != fmt.Sprint(want) {
		t.Fatalf("slots = %v, want %v (cancelled/no-show free, pending blocks)", slots, want)
	}
}

func TestCreateUsesStoreOfferingPriceNotClientPrice(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)

	a, err := svc.Create(1, CreateAppointmentRequest{
		StoreID: 1, StationID: 1, ScheduledStart: start, TotalAmount: 1,
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1, ServiceName: "改过的名字", Price: 1, DurationMin: 5}},
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if a.TotalAmount != 26800 {
		t.Fatalf("TotalAmount = %d, want the offering price 26800", a.TotalAmount)
	}
	if want := start.Add(90 * time.Minute); !a.ScheduledEnd.Equal(want) {
		t.Fatalf("ScheduledEnd = %v, want %v (offering duration)", a.ScheduledEnd, want)
	}
	if len(repo.createdItems) != 1 || repo.createdItems[0].ServiceName != "全套SPA·小型犬" || repo.createdItems[0].Price != 26800 {
		t.Fatalf("items = %#v", repo.createdItems)
	}
}

func TestCreateRejectsUnknownOrOtherStoreOffering(t *testing.T) {
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		store   int64
		offerID int64
	}{{"unknown offering", 1, 404}, {"other store", 2, 1}} {
		repo := newMockRepo()
		_, err := NewService(repo).Create(1, CreateAppointmentRequest{
			StoreID: tc.store, ScheduledStart: start,
			Items: []CreateAppointmentItem{{ServiceOfferingID: tc.offerID, DurationMin: 30}},
		})
		if err == nil {
			t.Fatalf("%s: Create should fail", tc.name)
		}
		if len(repo.appointments) != 0 {
			t.Fatalf("%s: appointment created", tc.name)
		}
	}
}

func TestCreateRejectsPetOfAnotherCustomer(t *testing.T) {
	repo := newMockRepo()
	repo.petOwners[7] = petRef{1, 2}
	_, err := NewService(repo).Create(1, CreateAppointmentRequest{
		StoreID: 1, CustomerID: 1, PetID: 7, ScheduledStart: time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC),
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
	})
	if err == nil {
		t.Fatal("Create should reject a pet that belongs to another customer")
	}
	if len(repo.appointments) != 0 {
		t.Fatal("appointment created")
	}
}

func TestListAddsPetCustomerAndItems(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)
	member, err := svc.Create(1, CreateAppointmentRequest{
		StoreID: 1, CustomerID: 1, PetID: 1, ScheduledStart: start,
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
	})
	if err != nil {
		t.Fatalf("Create member booking: %v", err)
	}
	walkIn, err := svc.Create(1, CreateAppointmentRequest{
		StoreID: 1, ContactName: "李女士", ScheduledStart: start.Add(3 * time.Hour),
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
	})
	if err != nil {
		t.Fatalf("Create walk-in booking: %v", err)
	}

	list, total, err := svc.List(1, 1, "", time.Time{}, time.Time{}, 1, 20)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("List = %d items, total %d, err %v", len(list), total, err)
	}
	byID := map[int64]AppointmentView{}
	for _, v := range list {
		byID[v.ID] = v
	}
	m := byID[member.ID]
	if m.Pet == nil || m.Pet.Name != "布丁" || m.Customer == nil || m.Customer.Name != "王梓萱" {
		t.Fatalf("member booking pet/customer = %+v / %+v", m.Pet, m.Customer)
	}
	if len(m.Items) != 1 || m.Items[0].ServiceName != "全套SPA·小型犬" {
		t.Fatalf("member booking items = %+v", m.Items)
	}
	w := byID[walkIn.ID]
	if w.Pet != nil || w.Customer != nil || w.ContactName != "李女士" || len(w.Items) != 1 {
		t.Fatalf("walk-in view = %+v", w)
	}
}

// --- Tenant isolation ---

type recordingSettingsProvider struct {
	tenants []int64
}

func (r *recordingSettingsProvider) GetAll(tenantID, storeID int64) (map[string]interface{}, error) {
	r.tenants = append(r.tenants, tenantID)
	return map[string]interface{}{}, nil
}

// newTwoTenantRepo has tenant 1's default data plus tenant 2 records whose
// IDs tenant 1 must not be able to use.
func newTwoTenantRepo() *mockRepo {
	repo := newMockRepo()
	repo.offerings[50] = ServiceOffering{ID: 50, Name: "别家SPA", Price: 100, DurationMin: 30}
	repo.offeringTenant[50] = 2
	repo.customers[60] = 2
	repo.petOwners[61] = petRef{2, 60}
	repo.stations[70] = stationRef{2, 1}
	repo.staff[80] = 2
	return repo
}

func TestCreateRejectsOtherTenantReferencesLikeMissingOnes(t *testing.T) {
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)
	base := func() CreateAppointmentRequest {
		return CreateAppointmentRequest{
			StoreID: 1, CustomerID: 1, PetID: 1, StationID: 1, StaffUserID: 4, ScheduledStart: start,
			Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
		}
	}
	cases := []struct {
		name           string
		other, missing func(*CreateAppointmentRequest)
	}{
		{"customer", func(r *CreateAppointmentRequest) { r.CustomerID, r.PetID = 60, 0 },
			func(r *CreateAppointmentRequest) { r.CustomerID, r.PetID = 999, 0 }},
		{"pet", func(r *CreateAppointmentRequest) { r.CustomerID, r.PetID = 0, 61 },
			func(r *CreateAppointmentRequest) { r.CustomerID, r.PetID = 0, 999 }},
		{"offering", func(r *CreateAppointmentRequest) { r.Items[0].ServiceOfferingID = 50 },
			func(r *CreateAppointmentRequest) { r.Items[0].ServiceOfferingID = 999 }},
		{"station", func(r *CreateAppointmentRequest) { r.StationID = 70 },
			func(r *CreateAppointmentRequest) { r.StationID = 999 }},
		{"item station", func(r *CreateAppointmentRequest) { r.Items[0].StationID = 70 },
			func(r *CreateAppointmentRequest) { r.Items[0].StationID = 999 }},
		{"staff", func(r *CreateAppointmentRequest) { r.StaffUserID = 80 },
			func(r *CreateAppointmentRequest) { r.StaffUserID = 999 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newTwoTenantRepo()
			svc := NewService(repo)
			otherReq, missingReq := base(), base()
			tc.other(&otherReq)
			tc.missing(&missingReq)

			_, errOther := svc.Create(1, otherReq)
			_, errMissing := svc.Create(1, missingReq)

			var a, b *apperr.AppError
			if !errors.As(errOther, &a) || !errors.As(errMissing, &b) {
				t.Fatalf("errors = %v / %v, want AppErrors", errOther, errMissing)
			}
			if a.Code != b.Code || a.Message != b.Message {
				t.Fatalf("other tenant's %s gave %v, missing one gave %v", tc.name, a, b)
			}
			if len(repo.appointments) != 0 {
				t.Fatalf("appointment created")
			}
		})
	}

	// The same request with tenant 1's own records still works.
	repo := newTwoTenantRepo()
	a, err := NewService(repo).Create(1, base())
	if err != nil {
		t.Fatalf("own-tenant Create error = %v", err)
	}
	if a.TenantID != 1 || len(repo.createdItems) != 1 || repo.createdItems[0].TenantID != 1 {
		t.Fatalf("tenant not set on appointment %+v / items %+v", a, repo.createdItems)
	}
}

func TestOtherTenantAppointmentIsNotFound(t *testing.T) {
	repo := newMockRepo()
	repo.appointments[1] = &Appointment{ID: 1, TenantID: 2, StoreID: 1, Status: StatusPending}
	svc := NewService(repo)

	_, errGet := svc.GetByID(1, 1, 1)
	_, errMissing := svc.GetByID(1, 404, 1)
	errTransition := svc.Transition(1, 1, 1, ActionArrive)

	var g, m, tr *apperr.AppError
	if !errors.As(errGet, &g) || !errors.As(errMissing, &m) || !errors.As(errTransition, &tr) {
		t.Fatalf("errors = %v / %v / %v", errGet, errMissing, errTransition)
	}
	if g.Code != m.Code || g.Message != m.Message || tr.Code != m.Code || tr.Message != m.Message {
		t.Fatalf("other tenant's appointment distinguishable: get %v, transition %v, missing %v", g, tr, m)
	}
	if repo.appointments[1].Status != StatusPending {
		t.Fatalf("other tenant's appointment was transitioned")
	}
}

func TestListAndSlotsOnlySeeOwnTenant(t *testing.T) {
	repo := newTwoTenantRepo()
	station := int64(1)
	loc, _ := time.LoadLocation("Asia/Shanghai")
	at := func(h int) time.Time { return time.Date(2026, 6, 3, h, 0, 0, 0, loc) }
	// Tenant 2 booking in a store with the same ID, on a station with the same ID.
	repo.appointments[9] = &Appointment{ID: 9, TenantID: 2, StoreID: 1, StationID: &station, Status: StatusPending,
		CustomerID: int64Ptr(60), PetID: int64Ptr(61), ScheduledStart: at(10), ScheduledEnd: at(11)}
	settings := &recordingSettingsProvider{}
	notifier := &fakeNotifier{}
	svc := NewService(repo, WithSettings(settings), WithNotifier(notifier))

	for _, store := range []int64{1, 0} {
		list, total, err := svc.List(1, store, "", time.Time{}, time.Time{}, 1, 20)
		if err != nil || total != 0 || len(list) != 0 {
			t.Fatalf("List(tenant 1, store %d) = %+v, total %d, err %v; want nothing", store, list, total, err)
		}
	}
	slots, err := svc.GetAvailableSlots(1, 1, station, time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetAvailableSlots error = %v", err)
	}
	if !slices.Contains(slots, "10:00-10:30") {
		t.Fatalf("tenant 2 booking blocked tenant 1 slots: %v", slots)
	}
	if len(settings.tenants) != 1 || settings.tenants[0] != 1 {
		t.Fatalf("settings read for tenants %v, want [1]", settings.tenants)
	}

	if _, err := svc.Create(1, CreateAppointmentRequest{StoreID: 1, CustomerID: 1, ScheduledStart: at(14),
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}}}); err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if len(notifier.sent) != 2 || notifier.sent[0].TenantID != 1 || notifier.sent[1].TenantID != 1 {
		t.Fatalf("notification = %+v, want TenantID 1", notifier.sent)
	}
}

func int64Ptr(v int64) *int64 { return &v }

func TestGetAvailableSlotsRejectsOtherTenantsStation(t *testing.T) {
	repo := newMockRepo()
	repo.stations[71] = stationRef{2, 1} // tenant 2's station
	svc := NewService(repo)
	date := time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC)

	_, other := svc.GetAvailableSlots(1, 1, 71, date)
	_, missing := svc.GetAvailableSlots(1, 1, 404, date)
	if other == nil || missing == nil || other.Error() != missing.Error() {
		t.Fatalf("other tenant's station: %v, missing station: %v; want the same not-found error", other, missing)
	}
}

func TestGetWeekScheduleRejectsOtherTenantsStation(t *testing.T) {
	repo := newMockRepo()
	repo.stations[72] = stationRef{2, 1} // tenant 2's station
	svc := NewService(repo)
	week := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	_, other := svc.GetWeekSchedule(1, 1, 72, week)
	_, missing := svc.GetWeekSchedule(1, 1, 404, week)
	if other == nil || missing == nil || other.Error() != missing.Error() {
		t.Fatalf("other tenant's station: %v, missing station: %v; want the same not-found error", other, missing)
	}
	if _, err := svc.GetWeekSchedule(1, 1, 1, week); err != nil {
		t.Fatalf("own station: %v", err)
	}
}
