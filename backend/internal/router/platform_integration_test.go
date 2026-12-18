package router

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pawprint/backend/internal/pkg/errcode"
)

// TestIntegrationPlatformOnboarding: a platform operator onboards a tenant,
// whose admin can then log in and work with the defaults it was given.
func TestIntegrationPlatformOnboarding(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000
	opsName, code := fmt.Sprintf("ops%d", n), fmt.Sprintf("acme-%d", n)
	hash, _ := bcrypt.GenerateFromPassword([]byte("platform-password"), bcrypt.MinCost)
	e.db.Exec(`INSERT INTO platform_admins (username, password_hash) VALUES (?, ?)`, opsName, string(hash))

	if status, _ := e.call(t, http.MethodPost, "/api/platform/auth/login", "", "", map[string]string{"username": opsName, "password": "nope"}); status != http.StatusUnauthorized {
		t.Fatalf("wrong platform password: %d", status)
	}
	status, resp := e.call(t, http.MethodPost, "/api/platform/auth/login", "", "", map[string]string{"username": opsName, "password": "platform-password"})
	if status != http.StatusOK {
		t.Fatalf("platform login: %d %v", status, resp)
	}
	ops := resp["data"].(map[string]interface{})["access"].(string)

	// The two kinds of token never work for each other's API.
	if status, _ := e.call(t, http.MethodGet, "/api/platform/tenants", e.token, "", nil); status != http.StatusUnauthorized {
		t.Fatalf("staff token on the platform API: %d", status)
	}
	if status, _ := e.call(t, http.MethodGet, "/api/v1/dashboard/summary", ops, "1", nil); status != http.StatusUnauthorized {
		t.Fatalf("platform token on a staff API: %d", status)
	}

	body := map[string]string{"code": code, "name": "Acme 宠物", "store_name": "Acme 一号店",
		"admin_username": "boss", "admin_password": "boss-password", "admin_display_name": "王老板"}
	status, resp = e.call(t, http.MethodPost, "/api/platform/tenants", ops, "", body)
	if status != http.StatusCreated {
		t.Fatalf("create tenant: %d %v", status, resp)
	}
	created := resp["data"].(map[string]interface{})
	tenantID := int64(created["id"].(float64))
	if created["code"] != code || created["store_count"].(float64) != 1 || created["user_count"].(float64) != 1 {
		t.Fatalf("created tenant = %v", created)
	}
	if _, resp := e.call(t, http.MethodPost, "/api/platform/tenants", ops, "", body); bodyCode(resp) != errcode.ResourceConflict {
		t.Fatalf("duplicate code: %v", resp)
	}
	bad := map[string]string{"code": "Bad Code", "name": "x", "store_name": "x", "admin_username": "x", "admin_password": "12345678"}
	if status, _ := e.call(t, http.MethodPost, "/api/platform/tenants", ops, "", bad); status != http.StatusBadRequest {
		t.Fatalf("invalid code: %d", status)
	}
	_, list := e.call(t, http.MethodGet, "/api/platform/tenants", ops, "", nil)
	found := false
	for _, item := range list["data"].([]interface{}) {
		found = found || item.(map[string]interface{})["code"] == code
	}
	if !found {
		t.Fatalf("new tenant not listed: %v", list)
	}

	// The defaults every tenant starts with.
	for table, want := range map[string]int64{"membership_tiers": 4, "service_categories": 5, "room_types": 5, "system_settings": 12, "stores": 1, "users": 1} {
		if got := e.scalar(t, fmt.Sprintf(`SELECT count(*) FROM %s WHERE tenant_id = ?`, table), tenantID); got != want {
			t.Errorf("%s of the new tenant = %d, want %d", table, got, want)
		}
	}

	// The tenant's admin logs in with the tenant code and can work.
	staffLogin := func(password string) (int, map[string]interface{}) {
		return e.call(t, http.MethodPost, "/api/v1/auth/login", "", "",
			map[string]string{"tenant_code": code, "username": "boss", "password": password})
	}
	status, resp = staffLogin("boss-password")
	if status != http.StatusOK {
		t.Fatalf("tenant admin login: %d %v", status, resp)
	}
	data := resp["data"].(map[string]interface{})
	stores := data["stores"].([]interface{})
	if len(stores) != 1 || stores[0].(map[string]interface{})["role"] != "super_admin" {
		t.Fatalf("tenant admin stores = %v", stores)
	}
	token, store := data["access"].(string), fmt.Sprint(int64(data["current_store_id"].(float64)))
	for _, path := range []string{"/api/v1/dashboard/summary", "/api/v1/settings", "/api/v1/customers?page=1&page_size=10", "/api/v1/boarding-orders/rooms"} {
		if status, resp := e.call(t, http.MethodGet, path, token, store, nil); status != http.StatusOK {
			t.Errorf("new tenant %s: %d %v", path, status, resp)
		}
	}
	_, settings := e.call(t, http.MethodGet, "/api/v1/settings", token, store, nil)
	if _, ok := settings["data"].(map[string]interface{})["store.business_hours"]; !ok {
		t.Errorf("new store has no business hours setting: %v", settings)
	}
	// Its mini-program customers can register (they need a membership tier).
	if status, resp := e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
		map[string]interface{}{"code": fmt.Sprintf("wx-new-%d", n), "store_id": data["current_store_id"]}); status != http.StatusOK {
		t.Errorf("mini-program login at the new tenant: %d %v", status, resp)
	}

	// Disable, enable, reset password.
	if status, _ := e.call(t, http.MethodPost, fmt.Sprintf("/api/platform/tenants/%d/disable", tenantID), ops, "", nil); status != http.StatusOK {
		t.Fatalf("disable: %d", status)
	}
	if _, resp := staffLogin("boss-password"); bodyCode(resp) != errcode.TenantDisabled {
		t.Fatalf("login to a disabled tenant: %v", resp)
	}
	e.call(t, http.MethodPost, fmt.Sprintf("/api/platform/tenants/%d/enable", tenantID), ops, "", nil)
	if status, _ := staffLogin("boss-password"); status != http.StatusOK {
		t.Fatalf("login after enable: %d", status)
	}
	if status, _ := e.call(t, http.MethodPost, fmt.Sprintf("/api/platform/tenants/%d/reset-password", tenantID), ops, "",
		map[string]string{"username": "ghost", "password": "new-password"}); status != http.StatusNotFound {
		t.Fatalf("reset password of an unknown user: %d", status)
	}
	for i := 0; i < 5; i++ { // lock the account
		staffLogin("wrong-password")
	}
	if status, _ := e.call(t, http.MethodPost, fmt.Sprintf("/api/platform/tenants/%d/reset-password", tenantID), ops, "",
		map[string]string{"username": "boss", "password": "new-password"}); status != http.StatusOK {
		t.Fatalf("reset password: %d", status)
	}
	if status, resp := staffLogin("new-password"); status != http.StatusOK {
		t.Fatalf("login with the reset password (and unlocked): %d %v", status, resp)
	}
	if status, _ := e.call(t, http.MethodPost, "/api/platform/tenants/999999/disable", ops, "", nil); status != http.StatusNotFound {
		t.Fatalf("disable unknown tenant: %d", status)
	}
}
