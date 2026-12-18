package router

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/jobs"
)

// fakeWechat stands in for WeChat's API server and records what was sent.
type fakeWechat struct {
	mu         sync.Mutex
	templates  []map[string]interface{}
	subscribes []map[string]interface{}
	busyUser   string
}

func (f *fakeWechat) handler(miniApp, mpApp string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var body map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&body)
		q := r.URL.Query()
		reply := func(v interface{}) { _ = json.NewEncoder(w).Encode(v) }
		switch r.URL.Path {
		case "/sns/jscode2session":
			if q.Get("appid") != miniApp {
				reply(map[string]interface{}{"errcode": 40013})
				return
			}
			who := strings.TrimPrefix(q.Get("js_code"), "code") // codeA -> A
			reply(map[string]string{"openid": "o" + who, "unionid": "u" + who})
		case "/cgi-bin/stable_token":
			reply(map[string]interface{}{"access_token": "AT-" + fmt.Sprint(body["appid"]), "expires_in": 7200})
		case "/cgi-bin/user/info":
			if q.Get("access_token") != "AT-"+mpApp {
				reply(map[string]interface{}{"errcode": 40001})
				return
			}
			open := q.Get("openid") // mpA -> uA
			reply(map[string]interface{}{"openid": open, "unionid": "u" + strings.TrimPrefix(open, "mp"), "subscribe": 1})
		case "/cgi-bin/user/get":
			if q.Get("next_openid") == "" {
				reply(map[string]interface{}{"total": 2, "count": 2, "data": map[string][]string{"openid": {"mpA", "mpC"}}, "next_openid": "mpC"})
			} else {
				reply(map[string]interface{}{"total": 2, "count": 0, "next_openid": ""})
			}
		case "/cgi-bin/user/info/batchget":
			var out []map[string]interface{}
			for _, u := range body["user_list"].([]interface{}) {
				open := u.(map[string]interface{})["openid"].(string)
				out = append(out, map[string]interface{}{"openid": open, "unionid": "u" + strings.TrimPrefix(open, "mp"), "subscribe": 1})
			}
			reply(map[string]interface{}{"user_info_list": out})
		case "/cgi-bin/message/template/send":
			if body["touser"] == f.busyUser {
				reply(map[string]interface{}{"errcode": -1, "errmsg": "system busy"})
				return
			}
			f.templates = append(f.templates, body)
			reply(map[string]interface{}{"errcode": 0, "msgid": 1})
		case "/cgi-bin/message/subscribe/send":
			f.subscribes = append(f.subscribes, body)
			reply(map[string]interface{}{"errcode": 0})
		default:
			reply(map[string]interface{}{"errcode": 40004, "errmsg": "unknown " + r.URL.Path})
		}
	}
}

func mpSign(token, ts, nonce string) string {
	p := []string{token, ts, nonce}
	sort.Strings(p)
	sum := sha1.Sum([]byte(strings.Join(p, "")))
	return hex.EncodeToString(sum[:])
}

// TestIntegrationWechatNotifications walks WeChat notifications end to end
// with a stand-in for WeChat: a customer who follows the official account
// gets template messages; one who does not, but allowed it in the
// mini-program, gets a subscribe message; failures are retried; follow
// events and the follower sync keep followers matched by UnionID.
func TestIntegrationWechatNotifications(t *testing.T) {
	n := time.Now().UnixNano() % 1_000_000_000
	miniApp, mpApp := fmt.Sprintf("wxMI%d", n), fmt.Sprintf("wxMP%d", n)
	fake := &fakeWechat{}
	srv := httptest.NewServer(fake.handler(miniApp, mpApp))
	defer srv.Close()
	adjust := func(c *config.Config) {
		c.WechatAPIBase = srv.URL
		c.FeatureWechatEnabled = true
	}
	e := newTestEnvWith(t, adjust)
	cfg := &config.Config{Timezone: "Asia/Shanghai", TenantSecretKey: testSecretKey}
	adjust(cfg)
	runner := jobs.New(e.appDB, cfg)

	// A merchant of its own, so no other test's logins meet its WeChat apps.
	admin, store := newAttacker(t, e)
	own := fmt.Sprint(store)
	var tenant int64
	var tenantCode string
	e.db.Raw(`SELECT tenant_id FROM stores WHERE id = ?`, store).Scan(&tenant)
	e.db.Raw(`SELECT code FROM tenants WHERE id = ?`, tenant).Scan(&tenantCode)

	tpl := map[string]string{
		"tpl.appointment_confirmed": "T-CONF", "data.appointment_confirmed": "thing1={serviceName}\ntime2={time}\nthing3={storeName}",
		"tpl.visit_reminder": "T-VISIT", "data.visit_reminder": "thing1={petName}\ntime2={time}",
	}
	mpExtra := map[string]string{"server_token": "tok"}
	for k, v := range tpl {
		mpExtra[k] = v
	}
	for kind, body := range map[string]interface{}{
		"wechat_mini": map[string]interface{}{"app_id": miniApp, "secret": "mini-secret", "extra": tpl},
		"wechat_mp":   map[string]interface{}{"app_id": mpApp, "secret": "mp-secret", "extra": mpExtra},
	} {
		if status, resp := e.call(t, http.MethodPut, "/api/v1/integrations/"+kind, admin, own, body); status != http.StatusOK {
			t.Fatalf("save %s: %d %v", kind, status, resp)
		}
	}

	// A bookable service in the merchant's store.
	var category, service, offering int64
	must(t, e.db.Raw(`INSERT INTO service_categories (tenant_id, code, name) VALUES (?, 'wash', '洗护') RETURNING id`, tenant).Scan(&category).Error)
	must(t, e.db.Raw(`INSERT INTO services (tenant_id, category_id, name) VALUES (?, ?, '通知洗护') RETURNING id`, tenant, category).Scan(&service).Error)
	must(t, e.db.Raw(`INSERT INTO service_offerings (tenant_id, store_id, service_id, price, duration_min, bookable_online, status)
		VALUES (?, ?, ?, 9900, 60, true, 1) RETURNING id`, tenant, store, service).Scan(&offering).Error)
	must(t, e.db.Exec(`INSERT INTO stations (tenant_id, store_id, name) VALUES (?, ?, '工位')`, tenant, store).Error)

	// Mini-program requests carry the merchant's AppID.
	wxCall := func(method, path, token string, body interface{}) (int, map[string]interface{}) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Wx-AppId", miniApp)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		var out map[string]interface{}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	login := func(who string) (string, int64) {
		t.Helper()
		status, resp := wxCall(http.MethodPost, "/api/v1/wx/auth/login", "", map[string]interface{}{"code": "code" + who, "store_id": store})
		if status != http.StatusOK {
			t.Fatalf("login %s: %d %v", who, status, resp)
		}
		d := resp["data"].(map[string]interface{})
		return d["token"].(string), int64(d["customer_id"].(float64))
	}
	tokenA, customerA := login("A")
	tokenB, customerB := login("B")
	if got := e.scalar(t, `SELECT count(*) FROM customers WHERE id = ? AND wechat_unionid = 'uA'`, customerA); got != 1 {
		t.Fatal("login did not record the UnionID")
	}

	// The official account's server check, and a follow event from A.
	cb := fmt.Sprintf("/api/v1/wechat-mp/%s/events", tenantCode)
	signed := func(token string) string {
		return fmt.Sprintf("?signature=%s&timestamp=1700000000&nonce=n1", mpSign(token, "1700000000", "n1"))
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, cb+signed("tok")+"&echostr=hello", nil))
	if w.Code != http.StatusOK || w.Body.String() != "hello" {
		t.Fatalf("server check: %d %q", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	e.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, cb+signed("forged")+"&echostr=hello", nil))
	if w.Code != http.StatusForbidden {
		t.Fatalf("forged signature: %d", w.Code)
	}
	event := func(openID, ev string) {
		t.Helper()
		body := fmt.Sprintf(`<xml><ToUserName><![CDATA[gh_x]]></ToUserName><FromUserName><![CDATA[%s]]></FromUserName><CreateTime>1700000000</CreateTime><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[%s]]></Event></xml>`, openID, ev)
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, httptest.NewRequest(http.MethodPost, cb+signed("tok"), strings.NewReader(body)))
		if w.Code != http.StatusOK || w.Body.String() != "success" {
			t.Fatalf("%s event: %d %q", ev, w.Code, w.Body.String())
		}
	}
	event("mpA", "subscribe")
	if got := e.scalar(t, `SELECT count(*) FROM wechat_mp_followers WHERE tenant_id = ? AND openid = 'mpA' AND unionid = 'uA' AND subscribed`, tenant); got != 1 {
		t.Fatal("follow event not recorded with its UnionID")
	}

	// B allows the visit reminder in the mini-program (not the confirmation).
	_, resp := wxCall(http.MethodGet, fmt.Sprintf("/api/v1/wx/subscribe-templates?store_id=%d", store), "", nil)
	if fmt.Sprint(resp["data"]) != "map[appointment_confirmed:T-CONF visit_reminder:T-VISIT]" {
		t.Fatalf("subscribe templates: %v", resp)
	}
	if status, resp := wxCall(http.MethodPost, "/api/v1/wx/subscriptions", tokenB, map[string]interface{}{"store_id": store, "accepted": []string{"T-VISIT"}}); status != http.StatusOK {
		t.Fatalf("subscribe: %d %v", status, resp)
	}

	// Both book.
	book := func(token, who string, at string) int64 {
		t.Helper()
		_, resp := wxCall(http.MethodPost, "/api/v1/wx/pets", token, map[string]interface{}{"store_id": store, "name": "宠物" + who, "species": 1})
		pet := resp["data"].(map[string]interface{})["id"]
		status, resp := wxCall(http.MethodPost, "/api/v1/wx/appointments", token, map[string]interface{}{
			"store_id": store, "pet_id": pet, "service_offering_id": offering, "scheduled_start": at,
		})
		if status != http.StatusCreated {
			t.Fatalf("book %s: %d %v", who, status, resp)
		}
		return int64(resp["data"].(map[string]interface{})["id"].(float64))
	}
	book(tokenA, "A", "2031-03-05T10:00:00+08:00")
	book(tokenB, "B", "2031-03-05T14:00:00+08:00")
	if got := e.scalar(t, `SELECT count(*) FROM notification_logs WHERE tenant_id = ? AND channel = 'wechat_mp' AND status = 'pending'`, tenant); got != 2 {
		t.Fatalf("queued WeChat confirmations = %d, want 2", got)
	}

	res, ran, err := runner.DeliverOnce(time.Now())
	if err != nil || !ran {
		t.Fatalf("deliver: %+v %v %v", res, ran, err)
	}
	// A follows: a template message that opens the mini-program.
	if len(fake.templates) != 1 {
		t.Fatalf("template messages: %v", fake.templates)
	}
	m := fake.templates[0]
	data := fmt.Sprint(m["data"])
	mini := m["miniprogram"].(map[string]interface{})
	if m["touser"] != "mpA" || m["template_id"] != "T-CONF" || !strings.Contains(data, "通知洗护") ||
		!strings.Contains(data, "3月5日 周三 10:00") || mini["appid"] != miniApp ||
		!strings.HasPrefix(fmt.Sprint(mini["pagepath"]), "pages/messages/messages?id=") {
		t.Fatalf("template message: %v", m)
	}
	// B neither follows nor allowed the confirmation: skipped.
	statusOf := func(customer int64, code string) string {
		var s string
		e.db.Raw(`SELECT status || '/' || COALESCE(delivered_via, '') FROM notification_logs
			WHERE customer_id = ? AND template_code = ? AND channel = 'wechat_mp' ORDER BY id DESC LIMIT 1`, customer, code).Scan(&s)
		return s
	}
	if got := statusOf(customerA, "appointment_confirmed"); got != "sent/mp" {
		t.Fatalf("A's confirmation: %s", got)
	}
	if got := statusOf(customerB, "appointment_confirmed"); got != "skipped/" {
		t.Fatalf("B's confirmation: %s", got)
	}

	// B's visit reminder goes as the subscribe message B allowed, once.
	var apptB int64
	must(t, e.db.Raw(`INSERT INTO appointments (tenant_id, store_id, customer_id, source, status, scheduled_start, scheduled_end)
		VALUES (?, ?, ?, 2, 'pending', ?, ?) RETURNING id`, tenant, store, customerB, time.Now().Add(3*time.Hour), time.Now().Add(4*time.Hour)).Scan(&apptB).Error)
	if _, err := runner.RunOnce(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.DeliverOnce(time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(fake.subscribes) != 1 || fake.subscribes[0]["touser"] != "oB" || fake.subscribes[0]["template_id"] != "T-VISIT" {
		t.Fatalf("subscribe messages: %v", fake.subscribes)
	}
	if got := statusOf(customerB, "visit_reminder"); got != "sent/wxa" {
		t.Fatalf("B's reminder: %s", got)
	}
	if got := e.scalar(t, `SELECT remaining FROM wx_subscriptions WHERE customer_id = ? AND template_code = 'visit_reminder'`, customerB); got != 0 {
		t.Fatalf("grant not used: %d left", got)
	}

	// WeChat busy: retried later, not lost.
	fake.busyUser = "mpA"
	book(tokenA, "A2", "2031-03-06T10:00:00+08:00")
	if _, _, err := runner.DeliverOnce(time.Now()); err != nil {
		t.Fatal(err)
	}
	var retries int64
	var next time.Time
	e.db.Raw(`SELECT retry_count FROM notification_logs WHERE customer_id = ? AND channel = 'wechat_mp' AND status = 'pending' ORDER BY id DESC LIMIT 1`, customerA).Scan(&retries)
	e.db.Raw(`SELECT scheduled_at FROM notification_logs WHERE customer_id = ? AND channel = 'wechat_mp' AND status = 'pending' ORDER BY id DESC LIMIT 1`, customerA).Scan(&next)
	if retries != 1 || !next.After(time.Now()) {
		t.Fatalf("busy: retry_count %d, next try %v", retries, next)
	}
	fake.busyUser = ""
	if _, _, err := runner.DeliverOnce(next.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(customerA, "appointment_confirmed"); got != "sent/mp" || len(fake.templates) != 2 {
		t.Fatalf("after the retry: %s, %d template messages", got, len(fake.templates))
	}

	// Unfollow; the sync finds the current followers again (A and C).
	event("mpA", "unsubscribe")
	if got := e.scalar(t, `SELECT count(*) FROM wechat_mp_followers WHERE tenant_id = ? AND openid = 'mpA' AND subscribed`, tenant); got != 0 {
		t.Fatal("unfollow not recorded")
	}
	must(t, e.db.Exec(`INSERT INTO wechat_mp_followers (tenant_id, openid, unionid, subscribed, updated_at)
		VALUES (?, 'mpGone', 'uGone', true, now() - interval '1 day')`, tenant).Error)
	if seen, ran, err := runner.SyncFollowersOnce(time.Now()); err != nil || !ran || seen < 2 {
		t.Fatalf("sync: %d %v %v", seen, ran, err)
	}
	var followers string
	e.db.Raw(`SELECT string_agg(openid || ':' || COALESCE(unionid, '') || ':' || subscribed::text, ',' ORDER BY openid)
		FROM wechat_mp_followers WHERE tenant_id = ?`, tenant).Scan(&followers)
	if followers != "mpA:uA:true,mpC:uC:true,mpGone:uGone:false" {
		t.Fatalf("followers after sync: %s", followers)
	}
}
