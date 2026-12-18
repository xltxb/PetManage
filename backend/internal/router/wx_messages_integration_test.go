package router

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestIntegrationWxMessages: a booking made in the mini-program sends a
// confirmation, which the customer reads in 消息 with the store, service
// and time filled in. Staff notifications never show; reading clears the
// unread count.
func TestIntegrationWxMessages(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000

	var store int64
	e.db.Raw(`INSERT INTO stores (tenant_id, code, name) VALUES (1, ?, '消息测试店') RETURNING id`, fmt.Sprintf("MS%d", n)).Scan(&store)
	e.db.Exec(`INSERT INTO stations (tenant_id, store_id, name) VALUES (1, ?, '工位')`, store)
	var offering int64
	e.db.Raw(`INSERT INTO service_offerings (tenant_id, store_id, service_id, price, duration_min, bookable_online, status)
		SELECT 1, ?, id, 9900, 60, true, 1 FROM services WHERE tenant_id = 1 ORDER BY id LIMIT 1 RETURNING id`, store).Scan(&offering)
	serviceName := ""
	e.db.Raw(`SELECT s.name FROM services s JOIN service_offerings o ON o.service_id = s.id WHERE o.id = ?`, offering).Scan(&serviceName)

	status, resp := e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
		map[string]interface{}{"code": fmt.Sprintf("wx-msg-%d", n), "store_id": store})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, resp)
	}
	d := resp["data"].(map[string]interface{})
	token := d["token"].(string)
	customer := int64(d["customer_id"].(float64))

	get := func(path string) interface{} {
		t.Helper()
		status, resp := e.call(t, http.MethodGet, path, token, "", nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s: %d %v", path, status, resp)
		}
		return resp["data"]
	}
	if list := get("/api/v1/wx/messages").([]interface{}); len(list) != 0 {
		t.Fatalf("new customer's messages: %v", list)
	}

	_, resp = e.call(t, http.MethodPost, "/api/v1/wx/pets", token, "", map[string]interface{}{"store_id": store, "name": "消息豆豆", "species": 1})
	pet := int64(resp["data"].(map[string]interface{})["id"].(float64))
	status, resp = e.call(t, http.MethodPost, "/api/v1/wx/appointments", token, "", map[string]interface{}{
		"store_id": store, "pet_id": pet, "service_offering_id": offering, "scheduled_start": "2031-03-05T10:00:00+08:00",
	})
	if status != http.StatusCreated {
		t.Fatalf("book: %d %v", status, resp)
	}
	// The same event logged on a second channel is listed once; a staff
	// notification about this customer never shows.
	e.db.Exec(`INSERT INTO notification_logs (tenant_id, store_id, customer_id, template_code, channel, payload, status, created_at)
		SELECT tenant_id, store_id, customer_id, template_code, 'wechat_mp', payload, 'skipped', created_at
		FROM notification_logs WHERE customer_id = ? AND template_code = 'appointment_confirmed'`, customer)
	e.db.Exec(`INSERT INTO notification_logs (tenant_id, store_id, customer_id, template_code, channel, payload, status)
		VALUES (1, ?, ?, 'boarding_checkout', 'inapp', '{"petName":"消息豆豆"}', 'sent')`, store, customer)

	if c := get("/api/v1/wx/messages/unread-count").(map[string]interface{})["count"].(float64); c != 1 {
		t.Fatalf("unread = %v, want 1", c)
	}
	list := get("/api/v1/wx/messages").([]interface{})
	if len(list) != 1 {
		t.Fatalf("messages: %v", list)
	}
	m := list[0].(map[string]interface{})
	content := m["content"].(string)
	if m["title"] != "预约成功" || m["read"] != false || m["store_name"] != "消息测试店" || m["link"] != "/pages/my/my" ||
		!strings.Contains(content, "消息测试店") || !strings.Contains(content, serviceName) ||
		!strings.Contains(content, "3月5日 周三 10:00") || strings.Contains(content, "{") {
		t.Fatalf("message: %v", m)
	}

	if status, resp := e.call(t, http.MethodPost, "/api/v1/wx/messages/read", token, "", nil); status != http.StatusOK {
		t.Fatalf("read: %d %v", status, resp)
	}
	if c := get("/api/v1/wx/messages/unread-count").(map[string]interface{})["count"].(float64); c != 0 {
		t.Fatalf("unread after reading = %v", c)
	}
	if m := get("/api/v1/wx/messages").([]interface{})[0].(map[string]interface{}); m["read"] != true {
		t.Fatalf("message after reading: %v", m)
	}
	// Staff logs were not marked read.
	if got := e.scalar(t, `SELECT count(*) FROM notification_logs WHERE customer_id = ? AND template_code = 'boarding_checkout' AND read_at IS NULL`, customer); got != 1 {
		t.Fatal("reading messages touched a staff notification")
	}
}
