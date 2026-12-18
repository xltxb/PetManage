package router

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pawprint/backend/internal/config"
)

// TestIntegrationWxBindPhoneMerges: a member registered in store opens the
// mini-program, which first creates a separate account. Binding the
// member's phone merges that account into the member: everything moves
// over, balances add up, and the WeChat user logs in as the member.
func TestIntegrationWxBindPhoneMerges(t *testing.T) {
	e := newTestEnv(t)
	n := time.Now().UnixNano() % 1_000_000_000
	phone := fmt.Sprintf("13%09d", n)

	// The in-store member: 300.00 stored, 120 points, one pet.
	member := e.newCustomer(t, 30000)
	e.db.Exec(`UPDATE customers SET phone = ?, points_balance = 120, total_spend = 50000 WHERE id = ?`, phone, member)
	e.db.Exec(`INSERT INTO pets (tenant_id, customer_id, name, species) VALUES (1, ?, '到店可乐', 1)`, member)

	login := func(code string) (string, int64) {
		t.Helper()
		status, resp := e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
			map[string]interface{}{"code": code, "store_id": testStoreID})
		if status != http.StatusOK {
			t.Fatalf("login: %d %v", status, resp)
		}
		d := resp["data"].(map[string]interface{})
		return d["token"].(string), int64(d["customer_id"].(float64))
	}
	openid := fmt.Sprintf("o-merge-%d", n)
	token, account := login(openid)
	if account == member {
		t.Fatal("the first mini-program login found the member without a phone")
	}

	// In the mini-program account: a pet, and 50.00 the store recharged.
	if status, resp := e.call(t, http.MethodPost, "/api/v1/wx/pets", token, "",
		map[string]interface{}{"store_id": testStoreID, "name": "小程序豆豆", "species": 2}); status != http.StatusCreated {
		t.Fatalf("add pet: %d %v", status, resp)
	}
	if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/customers/%d/wallet", account),
		map[string]interface{}{"amount": 5000}); code != http.StatusOK {
		t.Fatalf("recharge: %d %v", code, resp)
	}

	// Bind the member's phone (development: the code is the phone).
	status, resp := e.call(t, http.MethodPost, "/api/v1/wx/me/phone", token, "",
		map[string]interface{}{"store_id": testStoreID, "code": phone})
	if status != http.StatusOK {
		t.Fatalf("bind phone: %d %v", status, resp)
	}
	d := resp["data"].(map[string]interface{})
	if d["merged"] != true || int64(d["customer_id"].(float64)) != member {
		t.Fatalf("bind result: %v", d)
	}
	memberToken := d["token"].(string)

	// The old token is refused; logging in again gives the member.
	if status, _ := e.call(t, http.MethodGet, "/api/v1/wx/me", token, "", nil); status != http.StatusUnauthorized {
		t.Fatalf("old token after merge: %d", status)
	}
	if _, again := login(openid); again != member {
		t.Fatalf("login after merge: customer %d, want the member %d", again, member)
	}

	// Balances add up; both pets and the recharge are the member's now.
	_, resp = e.call(t, http.MethodGet, "/api/v1/wx/me", memberToken, "", nil)
	card := resp["data"].(map[string]interface{})
	if card["wallet_balance"].(float64) != 35000 || card["points_balance"].(float64) != 120 || card["phone"] == "" {
		t.Fatalf("member's card: %v", card)
	}
	_, resp = e.call(t, http.MethodGet, "/api/v1/wx/pets", memberToken, "", nil)
	if pets := resp["data"].([]interface{}); len(pets) != 2 {
		t.Fatalf("member's pets: %v", pets)
	}
	_, resp = e.call(t, http.MethodGet, "/api/v1/wx/wallet-transactions", memberToken, "", nil)
	ledger := resp["data"].([]interface{})
	top := ledger[0].(map[string]interface{})
	if top["type"] != "merge" || top["balance_after"].(float64) != 35000 || len(ledger) != 2 {
		t.Fatalf("wallet history after merge: %v", ledger)
	}
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE id = ? AND deleted_at IS NOT NULL AND wechat_openid IS NULL AND wallet_balance = 0`, account); got != 1 {
		t.Fatal("the mini-program account was not retired")
	}
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE id = ? AND wechat_openid = ?`, member, openid); got != 1 {
		t.Fatal("the member is not bound to the WeChat user")
	}

	// Another WeChat user cannot take the member's phone.
	otherToken, _ := login(fmt.Sprintf("o-other-%d", n))
	if status, resp := e.call(t, http.MethodPost, "/api/v1/wx/me/phone", otherToken, "",
		map[string]interface{}{"store_id": testStoreID, "code": phone}); status != http.StatusUnprocessableEntity {
		t.Fatalf("second WeChat user binding the member's phone: %d %v", status, resp)
	}
	// A phone nobody has is simply bound.
	free := fmt.Sprintf("15%09d", n)
	status, resp = e.call(t, http.MethodPost, "/api/v1/wx/me/phone", otherToken, "",
		map[string]interface{}{"store_id": testStoreID, "code": free})
	if status != http.StatusOK || resp["data"].(map[string]interface{})["merged"] != false {
		t.Fatalf("bind a free phone: %d %v", status, resp)
	}
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE phone = ? AND wechat_openid = ?`, free, fmt.Sprintf("o-other-%d", n)); got != 1 {
		t.Fatal("free phone not stored")
	}
}

// TestIntegrationWxBindPhoneProduction: in production the phone comes from
// WeChat's getuserphonenumber, called with an access token for the
// tenant's own mini-program.
func TestIntegrationWxBindPhoneProduction(t *testing.T) {
	appID := fmt.Sprintf("wxPH%d", time.Now().UnixNano()%1_000_000_000)
	openID := "o-" + appID
	phone := fmt.Sprintf("18%09d", time.Now().UnixNano()%1_000_000_000)
	var calls []string
	wechat := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		switch r.URL.Path {
		case "/sns/jscode2session":
			if r.URL.Query().Get("appid") == appID && r.URL.Query().Get("secret") == "ph-secret" {
				fmt.Fprintf(w, `{"openid":%q,"session_key":"k"}`, openID)
				return
			}
		case "/cgi-bin/stable_token":
			var body map[string]interface{}
			json.NewDecoder(r.Body).Decode(&body)
			if body["appid"] == appID && body["secret"] == "ph-secret" {
				w.Write([]byte(`{"access_token":"AT-` + appID + `","expires_in":7200}`))
				return
			}
		case "/wxa/business/getuserphonenumber":
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if r.URL.Query().Get("access_token") == "AT-"+appID && body["code"] == "phone-code" {
				fmt.Fprintf(w, `{"errcode":0,"phone_info":{"purePhoneNumber":%q,"countryCode":"86"}}`, phone)
				return
			}
		}
		w.Write([]byte(`{"errcode":40029,"errmsg":"invalid"}`))
	}))
	defer wechat.Close()

	e := newTestEnvWith(t, func(c *config.Config) {
		c.AppEnv = "prod"
		c.WechatAPIBase = wechat.URL
	})
	admin, store := newAttacker(t, e) // a second tenant, logged in as its admin
	if status, resp := e.call(t, http.MethodPut, "/api/v1/integrations/wechat_mini", admin, fmt.Sprint(store),
		map[string]string{"app_id": appID, "secret": "ph-secret"}); status != http.StatusOK {
		t.Fatalf("save integration: %d %v", status, resp)
	}

	send := func(path, token string, body interface{}) (int, map[string]interface{}) {
		var buf bytes.Buffer
		json.NewEncoder(&buf).Encode(body)
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Wx-AppId", appID)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		var out map[string]interface{}
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	status, resp := send("/api/v1/wx/auth/login", "", map[string]interface{}{"code": "login-code", "store_id": store})
	if status != http.StatusOK {
		t.Fatalf("login: %d %v", status, resp)
	}
	token := resp["data"].(map[string]interface{})["token"].(string)

	// A code WeChat rejects; in production the code is never taken as the phone.
	if status, _ := send("/api/v1/wx/me/phone", token, map[string]interface{}{"store_id": store, "code": phone}); status != http.StatusBadRequest {
		t.Fatalf("raw phone as code in production: %d", status)
	}
	status, resp = send("/api/v1/wx/me/phone", token, map[string]interface{}{"store_id": store, "code": "phone-code"})
	if status != http.StatusOK {
		t.Fatalf("bind: %d %v", status, resp)
	}
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE wechat_openid = ? AND phone = ? AND tenant_id <> 1`, openID, phone); got != 1 {
		t.Fatalf("phone not bound; WeChat calls %v", calls)
	}
	if !strings.Contains(strings.Join(calls, " "), "/cgi-bin/stable_token") {
		t.Fatalf("no access token fetched: %v", calls)
	}
}
