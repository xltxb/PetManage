package router

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"pawprint/backend/internal/pkg/errcode"
)

// TestIntegrationStoresAndStaff: a 商户管理员 adds a store and staff; a 店长
// manages the front desk of their own store only.
func TestIntegrationStoresAndStaff(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000
	storeCode := fmt.Sprintf("S%d", n)
	login := func(user, password string) (int, map[string]interface{}) {
		return e.call(t, http.MethodPost, "/api/v1/auth/login", "", "",
			map[string]string{"username": user, "password": password})
	}
	storeIDs := func(resp map[string]interface{}) map[int64]string {
		out := map[int64]string{}
		for _, s := range resp["data"].(map[string]interface{})["stores"].([]interface{}) {
			m := s.(map[string]interface{})
			out[int64(m["id"].(float64))] = m["role"].(string)
		}
		return out
	}

	// Add a store: it gets default room types and settings, and the admin manages it.
	status, resp := e.do(t, http.MethodPost, "/api/v1/stores", map[string]string{"code": storeCode, "name": "集成测试新店", "phone": "021-1234"})
	if status != http.StatusCreated {
		t.Fatalf("create store: %d %v", status, resp)
	}
	store := int64(resp["data"].(map[string]interface{})["id"].(float64))
	if _, resp := e.do(t, http.MethodPost, "/api/v1/stores", map[string]string{"code": storeCode, "name": "x"}); bodyCode(resp) != errcode.ResourceConflict {
		t.Fatalf("duplicate store code: %v", resp)
	}
	if got := e.scalar(t, `SELECT count(*) FROM room_types WHERE store_id = ?`, store); got != 5 {
		t.Errorf("room types of the new store = %d, want 5", got)
	}
	if got := e.scalar(t, `SELECT count(*) FROM system_settings WHERE store_id = ?`, store); got != 9 {
		t.Errorf("settings of the new store = %d, want 9", got)
	}
	if got := e.scalar(t, `SELECT count(*) FROM user_store_roles usr JOIN roles r ON r.id = usr.role_id
		WHERE usr.user_id = ? AND usr.store_id = ? AND r.code = 'super_admin'`, testAdminID, store); got != 1 {
		t.Errorf("admin not granted the new store")
	}

	// A 店长 for the new store, created by the admin.
	mgrName, deskName := fmt.Sprintf("mgr%d", n), fmt.Sprintf("desk%d", n)
	status, resp = e.do(t, http.MethodPost, "/api/v1/staff", map[string]interface{}{
		"username": mgrName, "display_name": "测试店长", "password": "manager-pw",
		"roles": []map[string]interface{}{{"store_id": store, "role": "store_manager"}}})
	if status != http.StatusCreated {
		t.Fatalf("create manager: %d %v", status, resp)
	}
	status, resp = login(mgrName, "manager-pw")
	if status != http.StatusOK || storeIDs(resp)[store] != "store_manager" {
		t.Fatalf("manager login: %d %v", status, resp)
	}
	mgr := resp["data"].(map[string]interface{})["access"].(string)
	own := fmt.Sprint(store)

	// The 店长 may not touch stores, the admin, or other stores' staff.
	if status, _ := e.call(t, http.MethodGet, "/api/v1/stores", mgr, own, nil); status != http.StatusForbidden {
		t.Errorf("manager listing stores: %d", status)
	}
	if _, resp := e.call(t, http.MethodPost, "/api/v1/staff", mgr, own, map[string]interface{}{
		"username": "sneaky" + mgrName, "password": "sneaky-pw",
		"roles": []map[string]interface{}{{"store_id": store, "role": "super_admin"}}}); bodyCode(resp) != errcode.Forbidden {
		t.Errorf("manager granting super_admin: %v", resp)
	}
	if _, resp := e.call(t, http.MethodPost, "/api/v1/staff", mgr, own, map[string]interface{}{
		"username": "elsewhere" + mgrName, "password": "elsewhere-pw",
		"roles": []map[string]interface{}{{"store_id": testStoreID, "role": "front_desk"}}}); bodyCode(resp) != errcode.Forbidden {
		t.Errorf("manager hiring for another store: %v", resp)
	}
	if status, _ := e.call(t, http.MethodPut, fmt.Sprintf("/api/v1/staff/%d", testAdminID), mgr, own,
		map[string]interface{}{"display_name": "x", "status": 2}); status != http.StatusNotFound {
		t.Errorf("manager disabling the admin: %d", status)
	}

	// The 店长 hires a front desk for their store, who can log in there.
	status, resp = e.call(t, http.MethodPost, "/api/v1/staff", mgr, own, map[string]interface{}{
		"username": deskName, "display_name": "新前台", "password": "desk-pw-1",
		"roles": []map[string]interface{}{{"store_id": store, "role": "front_desk"}}})
	if status != http.StatusCreated {
		t.Fatalf("manager hiring: %d %v", status, resp)
	}
	desk := int64(resp["data"].(map[string]interface{})["id"].(float64))
	_, list := e.call(t, http.MethodGet, "/api/v1/staff", mgr, own, nil)
	if items := list["data"].([]interface{}); len(items) != 1 || items[0].(map[string]interface{})["username"] != deskName {
		t.Errorf("manager's staff list = %v, want only the new front desk", items)
	}
	if status, resp := login(deskName, "desk-pw-1"); status != http.StatusOK || storeIDs(resp)[store] != "front_desk" {
		t.Fatalf("front desk login: %d %v", status, resp)
	}

	// Disable, reset password, enable.
	if status, _ := e.call(t, http.MethodPut, fmt.Sprintf("/api/v1/staff/%d", desk), mgr, own,
		map[string]interface{}{"display_name": "新前台", "phone": "", "status": 2}); status != http.StatusOK {
		t.Fatalf("disable: %d", status)
	}
	if status, _ := login(deskName, "desk-pw-1"); status != http.StatusUnauthorized {
		t.Errorf("disabled staff logged in: %d", status)
	}
	e.call(t, http.MethodPut, fmt.Sprintf("/api/v1/staff/%d", desk), mgr, own,
		map[string]interface{}{"display_name": "新前台", "status": 1})
	if status, _ := e.call(t, http.MethodPost, fmt.Sprintf("/api/v1/staff/%d/reset-password", desk), mgr, own,
		map[string]string{"password": "desk-pw-2"}); status != http.StatusOK {
		t.Fatalf("reset password: %d", status)
	}
	if status, _ := login(deskName, "desk-pw-2"); status != http.StatusOK {
		t.Errorf("login with the reset password: %d", status)
	}

	// Disabling the store removes it from its staff's store list.
	if _, resp := e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/stores/%d", testStoreID), map[string]interface{}{"name": "旗舰店", "status": 2}); bodyCode(resp) != errcode.BadRequest {
		t.Errorf("disabling the current store: %v", resp)
	}
	if status, _ := e.do(t, http.MethodPut, fmt.Sprintf("/api/v1/stores/%d", store), map[string]interface{}{"name": "集成测试新店", "status": 2}); status != http.StatusOK {
		t.Fatalf("disable store: %d", status)
	}
	if status, resp := login(deskName, "desk-pw-2"); status == http.StatusOK || bodyCode(resp) != errcode.Forbidden {
		t.Errorf("login with the only store disabled: %d %v", status, resp)
	}
	if _, resp := login("admin", "pawprint123"); storeIDs(resp)[store] != "" {
		t.Errorf("disabled store still in the admin's list")
	}
}
