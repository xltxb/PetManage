package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"pawprint/backend/internal/pkg/errcode"
)

// call sends one request with the given token and store header ("" = none).
func (e *testEnv) call(t *testing.T, method, path, token, store string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if store != "" {
		req.Header.Set("X-Store-Id", store)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func bodyCode(resp map[string]interface{}) int {
	c, _ := resp["code"].(float64)
	return int(c)
}

// TestIntegrationSecondTenant: a second tenant with its own "admin" logs in
// by tenant code, sees only its own stores and is cut off when disabled.
func TestIntegrationSecondTenant(t *testing.T) {
	e := newTestEnv(t)
	code := fmt.Sprintf("it%d", time.Now().UnixNano()%1_000_000_000)
	hash, _ := bcrypt.GenerateFromPassword([]byte("second-pw"), bcrypt.MinCost)

	var tenantID, storeID, userID int64
	e.db.Raw(`INSERT INTO tenants (code, name) VALUES (?, '集成测试商户') RETURNING id`, code).Scan(&tenantID)
	e.db.Raw(`INSERT INTO stores (tenant_id, code, name) VALUES (?, 'S1', '二号店') RETURNING id`, tenantID).Scan(&storeID)
	e.db.Raw(`INSERT INTO users (tenant_id, username, password_hash, display_name) VALUES (?, 'admin', ?, '二号管理员') RETURNING id`,
		tenantID, string(hash)).Scan(&userID)
	if tenantID == 0 || storeID == 0 || userID == 0 {
		t.Fatalf("setup: tenant=%d store=%d user=%d", tenantID, storeID, userID)
	}
	role := e.scalar(t, `SELECT id FROM roles WHERE code = 'super_admin'`)
	e.db.Exec(`INSERT INTO user_store_roles (tenant_id, user_id, store_id, role_id) VALUES (?, ?, ?, ?)`, tenantID, userID, storeID, role)
	// A stray role row pointing at the default tenant's store must grant nothing.
	e.db.Exec(`INSERT INTO user_store_roles (tenant_id, user_id, store_id, role_id) VALUES (?, ?, ?, ?)`, tenantID, userID, testStoreID, role)
	t.Cleanup(func() {
		e.db.Exec(`DELETE FROM user_store_roles WHERE user_id = ?`, userID)
		e.db.Exec(`DELETE FROM users WHERE id = ?`, userID)
		e.db.Exec(`DELETE FROM stores WHERE id = ?`, storeID)
		e.db.Exec(`DELETE FROM tenants WHERE id = ?`, tenantID)
	})

	// The same username in the default tenant has another password. The
	// failed attempt counts towards that admin's lockout, so reset it after.
	t.Cleanup(func() {
		e.db.Exec(`UPDATE users SET failed_login_count = 0, locked_until = NULL WHERE tenant_id = 1 AND username = 'admin'`)
	})
	if status, _ := e.call(t, http.MethodPost, "/api/v1/auth/login", "", "",
		map[string]string{"username": "admin", "password": "second-pw"}); status != http.StatusUnauthorized {
		t.Fatalf("default tenant with second tenant's password: %d", status)
	}

	status, resp := e.call(t, http.MethodPost, "/api/v1/auth/login", "", "",
		map[string]string{"tenant_code": code, "username": "admin", "password": "second-pw"})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, resp)
	}
	data := resp["data"].(map[string]interface{})
	if tn := data["tenant"].(map[string]interface{}); tn["code"] != code {
		t.Fatalf("tenant in login response = %v", tn)
	}
	stores := data["stores"].([]interface{})
	if len(stores) != 1 || int64(stores[0].(map[string]interface{})["id"].(float64)) != storeID {
		t.Fatalf("stores = %v, want only store %d", stores, storeID)
	}
	access, refresh := data["access"].(string), data["refresh"].(string)
	own := fmt.Sprint(storeID)

	if status, resp := e.call(t, http.MethodGet, "/api/v1/dashboard/summary", access, own, nil); status != http.StatusOK {
		t.Fatalf("own store: %d %v", status, resp)
	}
	if _, resp := e.call(t, http.MethodGet, "/api/v1/dashboard/summary", access, fmt.Sprint(testStoreID), nil); bodyCode(resp) != errcode.StoreForbidden {
		t.Fatalf("default tenant's store: %v", resp)
	}
	if _, resp := e.call(t, http.MethodPost, "/api/v1/auth/switch-store", access, "",
		map[string]int64{"store_id": testStoreID}); bodyCode(resp) != errcode.StoreForbidden {
		t.Fatalf("switch to default tenant's store: %v", resp)
	}

	// Disabling the tenant cuts off refresh and login at once, and its
	// tokens once the server's one-minute status cache has expired, which a
	// freshly started server stands in for here.
	e.db.Exec(`UPDATE tenants SET status = 2 WHERE id = ?`, tenantID)
	fresh := newTestEnv(t)
	if status, resp := fresh.call(t, http.MethodGet, "/api/v1/dashboard/summary", access, own, nil); status != http.StatusForbidden || bodyCode(resp) != errcode.TenantDisabled {
		t.Fatalf("disabled tenant request: %d %v", status, resp)
	}
	if _, resp := e.call(t, http.MethodPost, "/api/v1/auth/refresh", "", "",
		map[string]string{"refresh_token": refresh}); bodyCode(resp) != errcode.TenantDisabled {
		t.Fatalf("disabled tenant refresh: %v", resp)
	}
	if _, resp := e.call(t, http.MethodPost, "/api/v1/auth/login", "", "",
		map[string]string{"tenant_code": code, "username": "admin", "password": "second-pw"}); bodyCode(resp) != errcode.TenantDisabled {
		t.Fatalf("disabled tenant login: %v", resp)
	}

	// The default tenant is unaffected.
	if status, resp := e.do(t, http.MethodGet, "/api/v1/dashboard/summary", nil); status != http.StatusOK {
		t.Fatalf("default tenant after disabling the other: %d %v", status, resp)
	}
}
