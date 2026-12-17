package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pawprint/backend/internal/config"
)

// TestIntegrationWxProduction: in production the mini-program must send its
// AppID, which names the tenant, and the openid comes from WeChat with the
// tenant's own AppSecret, stored encrypted.
func TestIntegrationWxProduction(t *testing.T) {
	appID := fmt.Sprintf("wxIT%d", time.Now().UnixNano()%1_000_000_000)
	// A stand-in for WeChat's code2session: code "good" with the right
	// AppSecret gives an openid unique to this run.
	openID := "o-" + appID
	wechat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("appid") == appID && q.Get("secret") == "tenant-b-secret" && q.Get("js_code") == "good" {
			fmt.Fprintf(w, `{"openid":%q,"session_key":"k"}`, openID)
			return
		}
		w.Write([]byte(`{"errcode":40029,"errmsg":"invalid code"}`))
	}))
	defer wechat.Close()

	e := newTestEnvWith(t, func(c *config.Config) {
		c.AppEnv = "prod"
		c.WechatAPIBase = wechat.URL
	})
	token, store := newAttacker(t, e) // a second tenant, logged in as its admin
	own := fmt.Sprint(store)

	// The tenant registers its mini-program; the secret never comes back.
	status, resp := e.call(t, http.MethodPut, "/api/v1/integrations/wechat_mini", token, own,
		map[string]string{"app_id": appID, "secret": "tenant-b-secret"})
	if status != http.StatusOK {
		t.Fatalf("save integration: %d %v", status, resp)
	}
	_, list := e.call(t, http.MethodGet, "/api/v1/integrations", token, own, nil)
	raw := fmt.Sprint(list)
	if strings.Contains(raw, "tenant-b-secret") || !strings.Contains(raw, "secret_set:true") {
		t.Fatalf("integration list: %s", raw)
	}
	var stored []byte
	e.db.Raw(`SELECT secret_enc FROM tenant_integrations WHERE app_id = ?`, appID).Scan(&stored)
	if len(stored) == 0 || strings.Contains(string(stored), "tenant-b-secret") {
		t.Fatalf("secret not stored encrypted: %q", stored)
	}
	// Another tenant cannot claim the same AppID.
	if status, _ := e.do(t, http.MethodPut, "/api/v1/integrations/wechat_mini",
		map[string]string{"app_id": appID, "secret": "x"}); status != http.StatusUnprocessableEntity {
		t.Fatalf("default tenant taking the AppID: %d", status)
	}

	login := func(header string, storeID int64, code string) (int, map[string]interface{}) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/wx/auth/login",
			strings.NewReader(fmt.Sprintf(`{"code":%q,"store_id":%d}`, code, storeID)))
		req.Header.Set("Content-Type", "application/json")
		if header != "" {
			req.Header.Set("X-Wx-AppId", header)
		}
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		return w.Code, map[string]interface{}{"body": w.Body.String()}
	}

	if status, body := login(appID, store, "good"); status != http.StatusOK {
		t.Fatalf("login: %d %v", status, body)
	}
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE wechat_openid = ? AND tenant_id <> 1`, openID); got != 1 {
		t.Fatalf("customers with WeChat's openid in the tenant = %d, want 1", got)
	}
	for _, c := range []struct {
		name   string
		header string
		store  int64
		code   string
		want   int
	}{
		{"no AppID in production", "", store, "good", http.StatusBadRequest},
		{"AppID of another tenant's store", appID, testStoreID, "good", http.StatusNotFound},
		{"unregistered AppID", "wx-nobody", store, "good", http.StatusNotFound},
		{"code WeChat rejects", appID, store, "forged-openid", http.StatusUnauthorized},
		{"default tenant without a mini-program", "", testStoreID, "x", http.StatusBadRequest},
	} {
		if status, body := login(c.header, c.store, c.code); status != c.want {
			t.Errorf("%s: %d %v, want %d", c.name, status, body, c.want)
		}
	}
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE wechat_openid = 'forged-openid'`); got != 0 {
		t.Fatal("a rejected code became a customer")
	}
}
