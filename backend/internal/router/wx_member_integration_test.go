package router

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

// TestIntegrationWxMember checks what a mini-program customer sees of their
// membership: the card, stored-value and points history, and paid orders,
// after the store recharged, charged and refunded them in the admin app.
func TestIntegrationWxMember(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000

	status, resp := e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
		map[string]interface{}{"code": fmt.Sprintf("wx-member-%d", n), "store_id": testStoreID})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, resp)
	}
	data := resp["data"].(map[string]interface{})
	token := data["token"].(string)
	customer := int64(data["customer_id"].(float64))

	get := func(path string) interface{} {
		t.Helper()
		status, resp := e.call(t, http.MethodGet, path, token, "", nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s: %d %v", path, status, resp)
		}
		return resp["data"]
	}

	// A new customer: entry tier, nothing stored, no phone shown.
	me := get("/api/v1/wx/me").(map[string]interface{})
	if me["wallet_balance"].(float64) != 0 || me["phone"] != "" || me["tier"] == nil || me["next_tier"] == nil {
		t.Fatalf("new customer's card: %v", me)
	}
	if list := get("/api/v1/wx/orders").([]interface{}); len(list) != 0 {
		t.Fatalf("new customer's orders: %v", list)
	}

	// The store recharges 500.00 and charges two services from the wallet;
	// the second one is refunded.
	if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/customers/%d/wallet", customer),
		map[string]interface{}{"amount": 50000, "remark": "店内备注不给顾客看"}); code != http.StatusOK {
		t.Fatalf("recharge: %d %v", code, resp)
	}
	pay := func(name string, price int64) int64 {
		id := e.createSettlement(t, map[string]interface{}{
			"customer_id": customer, "biz_type": "service",
			"items": []map[string]interface{}{{"source_type": "appointment", "name": name, "unit_price": price}},
		})
		if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/pay", id),
			map[string]interface{}{"method": "wallet", "amount": price}); code != http.StatusOK {
			t.Fatalf("pay: %d %v", code, resp)
		}
		return id
	}
	pay("小程序洗护", 12000)
	refunded := pay("小程序美容", 8000)
	if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/refund", refunded),
		map[string]interface{}{"reason": "顾客要求"}); code != http.StatusOK {
		t.Fatalf("refund: %d %v", code, resp)
	}

	me = get("/api/v1/wx/me").(map[string]interface{})
	if me["wallet_balance"].(float64) != 50000-12000 {
		t.Fatalf("wallet after charges: %v", me)
	}

	// Stored value: newest first, with the store's name, without staff remarks.
	wallet := get("/api/v1/wx/wallet-transactions").([]interface{})
	var types []string
	for _, w := range wallet {
		m := w.(map[string]interface{})
		types = append(types, m["type"].(string))
		if m["store_name"] == "" {
			t.Fatalf("wallet entry without store: %v", m)
		}
		if _, ok := m["remark"]; ok {
			t.Fatalf("wallet entry shows the staff remark: %v", m)
		}
	}
	if fmt.Sprint(types) != "[refund consume consume recharge]" {
		t.Fatalf("wallet history = %v", types)
	}
	if last := wallet[0].(map[string]interface{}); last["balance_after"].(float64) != 38000 {
		t.Fatalf("balance after the refund: %v", last)
	}
	// Paging.
	if page := get("/api/v1/wx/wallet-transactions?page=2&page_size=3").([]interface{}); len(page) != 1 ||
		page[0].(map[string]interface{})["type"] != "recharge" {
		t.Fatalf("second page: %v", page)
	}

	// Paid orders with their items; the red-ink reversal of a refund is not one.
	orders := get("/api/v1/wx/orders").([]interface{})
	statuses := map[string]string{}
	for _, o := range orders {
		m := o.(map[string]interface{})
		items := m["items"].([]interface{})
		if len(items) != 1 || m["methods"] != "wallet" || m["store_name"] == "" {
			t.Fatalf("order: %v", m)
		}
		statuses[items[0].(map[string]interface{})["name"].(string)] = m["status"].(string)
		if m["paid_amount"].(float64) <= 0 {
			t.Fatalf("a reversal is listed as an order: %v", m)
		}
	}
	if len(orders) != 2 || statuses["小程序洗护"] != "paid" || statuses["小程序美容"] != "refunded" {
		t.Fatalf("orders: %v", orders)
	}

	// Points earned by the paid order show up.
	if pts := get("/api/v1/wx/points-transactions").([]interface{}); len(pts) == 0 {
		t.Fatal("no points history after paying")
	}

	// Without a token: 401.
	if status, _ := e.call(t, http.MethodGet, "/api/v1/wx/me", "", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("me without token: %d", status)
	}
}
