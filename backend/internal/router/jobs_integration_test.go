package router

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/jobs"
)

// TestIntegrationReminderJobs runs the reminder scans against the database
// as the application role: each pending appointment inside its store's
// window and each vaccine record coming due is reminded of once, on SMS and
// the official account, and shows in the customer's 消息.
func TestIntegrationReminderJobs(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000
	now := time.Now()
	runner := jobs.New(e.appDB, &config.Config{Timezone: "Asia/Shanghai"})

	// A store that reminds only 1 hour ahead.
	var shortStore int64
	must(t, e.db.Raw(`INSERT INTO stores (tenant_id, code, name) VALUES (1, ?, '一小时提醒店') RETURNING id`, fmt.Sprintf("JB%d", n)).Scan(&shortStore).Error)
	must(t, e.db.Exec(`INSERT INTO system_settings (tenant_id, store_id, key, value) VALUES (1, ?, 'appointment.visit_reminder_hours', '1')`, shortStore).Error)

	customer := e.newCustomer(t, 0)
	openid := fmt.Sprintf("o-jobs-%d", n)
	e.db.Exec(`UPDATE customers SET wechat_openid = ? WHERE id = ?`, openid, customer)
	var pet int64
	must(t, e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name, species) VALUES (1, ?, '提醒豆豆', 1) RETURNING id`, customer).Scan(&pet).Error)

	appt := func(store int64, status string, in time.Duration) int64 {
		var id int64
		must(t, e.db.Raw(`INSERT INTO appointments (tenant_id, store_id, customer_id, pet_id, source, status, scheduled_start, scheduled_end)
			VALUES (1, ?, ?, ?, 1, ?, ?, ?) RETURNING id`, store, customer, pet, status, now.Add(in), now.Add(in+time.Hour)).Scan(&id).Error)
		must(t, e.db.Exec(`INSERT INTO appointment_items (tenant_id, appointment_id, service_offering_id, service_name, price, duration_min)
			SELECT 1, ?, id, '提醒洗护', 100, 60 FROM service_offerings WHERE tenant_id = 1 ORDER BY id LIMIT 1`, id).Error)
		return id
	}
	soon := appt(testStoreID, "pending", 3*time.Hour)        // inside 24h: reminded
	later := appt(testStoreID, "pending", 30*time.Hour)      // outside 24h
	cancelled := appt(testStoreID, "cancelled", 2*time.Hour) // not pending
	past := appt(testStoreID, "pending", -2*time.Hour)       // already started
	shortWindow := appt(shortStore, "pending", 3*time.Hour)  // outside that store's 1h

	vaccine := func(kind string, dueInDays int) int64 {
		var id int64
		must(t, e.db.Raw(`INSERT INTO pet_health_records (tenant_id, pet_id, type, title, next_due_at)
			VALUES (1, ?, ?, '狂犬疫苗', (now() AT TIME ZONE 'Asia/Shanghai')::date + ?::int) RETURNING id`, pet, kind, dueInDays).Scan(&id).Error)
		return id
	}
	due := vaccine("vaccine", 3)
	farOff := vaccine("vaccine", 10)
	deworm := vaccine("deworm", 3)

	reminded := func(code, key string, id int64) int64 {
		return e.scalar(t, `SELECT count(*) FROM notification_logs WHERE customer_id = ? AND template_code = ? AND payload->>? = ?`,
			customer, code, key, fmt.Sprint(id))
	}

	res, err := runner.RunOnce(now)
	if err != nil || !res.Ran {
		t.Fatalf("run: %+v %v", res, err)
	}
	for name, c := range map[string]struct {
		code, key string
		id, want  int64
	}{
		"appointment within 24h":         {"visit_reminder", "appointment_id", soon, 2},
		"appointment in 30h":             {"visit_reminder", "appointment_id", later, 0},
		"cancelled appointment":          {"visit_reminder", "appointment_id", cancelled, 0},
		"appointment already started":    {"visit_reminder", "appointment_id", past, 0},
		"outside the store's 1h setting": {"visit_reminder", "appointment_id", shortWindow, 0},
		"vaccine due in 3 days":          {"vaccine_due", "health_record_id", due, 2},
		"vaccine due in 10 days":         {"vaccine_due", "health_record_id", farOff, 0},
		"deworming record":               {"vaccine_due", "health_record_id", deworm, 0},
	} {
		if got := reminded(c.code, c.key, c.id); got != c.want {
			t.Errorf("%s: %d logs, want %d", name, got, c.want)
		}
	}
	if got := e.scalar(t, `SELECT count(*) FROM notification_logs WHERE customer_id = ? AND template_code = 'visit_reminder'
		AND channel IN ('sms', 'wechat_mp') AND status = 'skipped'`, customer); got != 2 {
		t.Errorf("with SMS and WeChat off, both channel logs are skipped: %d", got)
	}

	// A second run reminds of nothing again.
	before := e.scalar(t, `SELECT count(*) FROM notification_logs WHERE customer_id = ?`, customer)
	if _, err := runner.RunOnce(now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if after := e.scalar(t, `SELECT count(*) FROM notification_logs WHERE customer_id = ?`, customer); after != before {
		t.Fatalf("second run added %d logs", after-before)
	}

	// While another server holds the lock, a run does nothing.
	conn, err := e.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	held, err := conn.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	if _, err := held.ExecContext(t.Context(), `SELECT pg_advisory_lock(7241001)`); err != nil {
		t.Fatal(err)
	}
	if res, err := runner.RunOnce(now); err != nil || res.Ran {
		t.Fatalf("run while locked: %+v %v", res, err)
	}
	held.ExecContext(t.Context(), `SELECT pg_advisory_unlock(7241001)`)

	// The customer reads both reminders in 消息, once each, filled in.
	status, resp := e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
		map[string]interface{}{"code": openid, "store_id": testStoreID})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, resp)
	}
	token := resp["data"].(map[string]interface{})["token"].(string)
	_, resp = e.call(t, http.MethodGet, "/api/v1/wx/messages", token, "", nil)
	byCode := map[string]string{}
	for _, m := range resp["data"].([]interface{}) {
		mm := m.(map[string]interface{})
		if _, dup := byCode[mm["code"].(string)]; dup {
			t.Fatalf("reminder listed twice: %v", resp["data"])
		}
		byCode[mm["code"].(string)] = mm["content"].(string)
	}
	if c := byCode["visit_reminder"]; !strings.Contains(c, "提醒豆豆") || !strings.Contains(c, "提醒洗护") || strings.Contains(c, "{") {
		t.Errorf("visit reminder: %q", c)
	}
	if c := byCode["vaccine_due"]; !strings.Contains(c, "提醒豆豆") || !strings.Contains(c, "狂犬疫苗") || strings.Contains(c, "{") {
		t.Errorf("vaccine reminder: %q", c)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
