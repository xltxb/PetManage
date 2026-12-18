package router

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestIntegrationWxBooking walks the mini-program's booking flow against the
// database: stores, the customer's pets, free slots, booking, my
// appointments and cancelling. A store takes as many bookings at once as it
// has stations.
func TestIntegrationWxBooking(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000

	// A fresh store of the default tenant with one station and one bookable service.
	var store int64
	e.db.Raw(`INSERT INTO stores (tenant_id, code, name) VALUES (1, ?, '小程序测试店') RETURNING id`, fmt.Sprintf("WX%d", n)).Scan(&store)
	e.db.Exec(`INSERT INTO stations (tenant_id, store_id, name) VALUES (1, ?, '唯一工位')`, store)
	var offering int64
	e.db.Raw(`INSERT INTO service_offerings (tenant_id, store_id, service_id, price, duration_min, bookable_online, status)
		SELECT 1, ?, id, 9900, 60, true, 1 FROM services WHERE tenant_id = 1 ORDER BY id LIMIT 1 RETURNING id`, store).Scan(&offering)

	status, resp := e.call(t, http.MethodGet, "/api/v1/wx/stores", "", "", nil)
	found := false
	for _, s := range resp["data"].([]interface{}) {
		found = found || int64(s.(map[string]interface{})["id"].(float64)) == store
	}
	if status != http.StatusOK || !found {
		t.Fatalf("stores: %d %v", status, resp)
	}

	status, resp = e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
		map[string]interface{}{"code": fmt.Sprintf("wx-book-%d", n), "store_id": store})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, resp)
	}
	token := resp["data"].(map[string]interface{})["token"].(string)

	// A new customer has no pets; they add one.
	if _, resp := e.call(t, http.MethodGet, "/api/v1/wx/pets", token, "", nil); len(resp["data"].([]interface{})) != 0 {
		t.Fatalf("new customer's pets: %v", resp)
	}
	status, resp = e.call(t, http.MethodPost, "/api/v1/wx/pets", token, "", map[string]interface{}{"store_id": store, "name": "小程序豆豆", "species": 2})
	if status != http.StatusCreated {
		t.Fatalf("add pet: %d %v", status, resp)
	}
	pet := int64(resp["data"].(map[string]interface{})["id"].(float64))

	date := "2031-03-05"
	slotsPath := fmt.Sprintf("/api/v1/wx/available-slots?store_id=%d&service_offering_id=%d&date=%s", store, offering, date)
	free := func() map[string]bool {
		_, resp := e.call(t, http.MethodGet, slotsPath, "", "", nil)
		out := map[string]bool{}
		for _, s := range resp["data"].([]interface{}) {
			m := s.(map[string]interface{})
			out[m["label"].(string)] = m["available"].(bool)
		}
		return out
	}
	if slots := free(); !slots["10:00"] || len(slots) != 23 { // 09:00..20:00 for a 60-minute service
		t.Fatalf("slots before booking: %v", slots)
	}

	book := func() (int, map[string]interface{}) {
		return e.call(t, http.MethodPost, "/api/v1/wx/appointments", token, "", map[string]interface{}{
			"store_id": store, "pet_id": pet, "service_offering_id": offering, "scheduled_start": date + "T10:00:00+08:00"})
	}
	status, resp = book()
	if status != http.StatusCreated {
		t.Fatalf("book: %d %v", status, resp)
	}
	appt := int64(resp["data"].(map[string]interface{})["id"].(float64))
	if slots := free(); slots["10:00"] || slots["09:30"] || !slots["11:00"] {
		t.Fatalf("slots after booking the only station at 10:00: %v", slots)
	}
	if status, _ := book(); status != http.StatusUnprocessableEntity {
		t.Fatalf("second booking of a full slot: %d", status)
	}

	_, resp = e.call(t, http.MethodGet, "/api/v1/wx/appointments", token, "", nil)
	mine := resp["data"].([]interface{})
	if len(mine) != 1 || mine[0].(map[string]interface{})["pet_name"] != "小程序豆豆" || mine[0].(map[string]interface{})["store_name"] != "小程序测试店" {
		t.Fatalf("my appointments: %v", mine)
	}

	if status, resp := e.call(t, http.MethodPost, fmt.Sprintf("/api/v1/wx/appointments/%d/cancel?store_id=%d", appt, store), token, "", nil); status != http.StatusOK {
		t.Fatalf("cancel: %d %v", status, resp)
	}
	if slots := free(); !slots["10:00"] {
		t.Fatalf("cancelled booking still holds the slot: %v", slots)
	}
}
