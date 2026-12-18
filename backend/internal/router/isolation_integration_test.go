package router

// Cross-tenant isolation (files/多租户改造方案.md §10). The default tenant
// (the "victim") owns a customer, pet, product, station, room, appointment,
// boarding order, settlement and a tenant-level setting. A second tenant's
// admin then calls every staff API route with the victim's IDs. Each route
// must answer as if the victim's rows did not exist, list nothing of theirs,
// and change nothing of theirs.
//
// Every /api/v1 route must appear in isolationCases: a new route fails this
// test until someone decides how it is checked.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const victimMarker = "甲方机密"

type victimIDs struct {
	customer, pet, product, station, room, appt, boarding, settlement int64
}

type isolationCase struct {
	path string                 // with {customer}, {pet}, … placeholders
	body map[string]interface{} // placeholders allowed in string values
	// kind: "read" = must succeed and show nothing of the victim;
	// "deny" = must fail (non-2xx); "own" = a legitimate write to the
	// attacker's own tenant, checked only through the victim snapshot.
	kind string
	// oneStoreOnly: the route refuses the "all stores" scope by design.
	oneStoreOnly bool
	// ownTable: the route returns the caller's own stores or staff (a list,
	// or the one it created). Their IDs come from other sequences and may
	// equal victim IDs of other tables by chance, so they are not compared
	// with those; instead every returned ID must be a row of this table
	// outside the victim's tenant.
	ownTable string
}

var isolationCases = map[string]isolationCase{
	"GET /api/v1/analytics/report":               {path: "/api/v1/analytics/report?start=2020-01-01&end=2035-12-31", kind: "read"},
	"GET /api/v1/dashboard/summary":              {path: "/api/v1/dashboard/summary", kind: "read", oneStoreOnly: true},
	"GET /api/v1/appointments":                   {path: "/api/v1/appointments?page=1&page_size=100", kind: "read"},
	"GET /api/v1/appointments/week":              {path: "/api/v1/appointments/week?station_id={station}&week_start=2030-01-07", kind: "deny-or-empty"},
	"GET /api/v1/appointments/service-offerings": {path: "/api/v1/appointments/service-offerings", kind: "read"},
	"GET /api/v1/appointments/stations":          {path: "/api/v1/appointments/stations", kind: "read"},
	"GET /api/v1/appointments/available-slots":   {path: "/api/v1/appointments/available-slots?station_id={station}&date=2030-01-09", kind: "deny-or-empty"},
	"GET /api/v1/appointments/:id":               {path: "/api/v1/appointments/{appt}", kind: "deny"},
	"POST /api/v1/appointments":                  {path: "/api/v1/appointments", kind: "deny", body: map[string]interface{}{"customer_id": "{customer}", "pet_id": "{pet}", "station_id": "{station}", "scheduled_start": "2030-01-09T02:00:00Z", "items": []interface{}{map[string]interface{}{"service_offering_id": 1, "service_name": "洗护", "price": 8800, "duration_min": 30}}}},
	"POST /api/v1/appointments/:id/transitions":  {path: "/api/v1/appointments/{appt}/transitions", kind: "deny", body: map[string]interface{}{"action": "arrive"}},
	"POST /api/v1/appointments/:id/cancel":       {path: "/api/v1/appointments/{appt}/cancel", kind: "deny", body: map[string]interface{}{"reason": "x"}},
	"GET /api/v1/boarding-orders":                {path: "/api/v1/boarding-orders?page=1&page_size=100", kind: "read"},
	"GET /api/v1/boarding-orders/rooms":          {path: "/api/v1/boarding-orders/rooms", kind: "read"},
	"GET /api/v1/boarding-orders/:id":            {path: "/api/v1/boarding-orders/{boarding}", kind: "deny"},
	"GET /api/v1/boarding-orders/:id/care-logs":  {path: "/api/v1/boarding-orders/{boarding}/care-logs", kind: "deny-or-empty"},
	"POST /api/v1/boarding-orders/check-in":      {path: "/api/v1/boarding-orders/check-in", kind: "deny", body: map[string]interface{}{"customer_id": "{customer}", "pet_id": "{pet}", "room_id": "{room}", "room_type_code": "small", "price_per_night": 8800, "planned_check_in": "2030-02-01T01:00:00Z", "planned_check_out": "2030-02-03T10:00:00Z"}},
	"POST /api/v1/boarding-orders/:id/check-out": {path: "/api/v1/boarding-orders/{boarding}/check-out", kind: "deny"},
	"POST /api/v1/boarding-orders/:id/cancel":    {path: "/api/v1/boarding-orders/{boarding}/cancel", kind: "deny", body: map[string]interface{}{"reason": "x"}},
	"POST /api/v1/boarding-orders/:id/care-logs": {path: "/api/v1/boarding-orders/{boarding}/care-logs", kind: "deny", body: map[string]interface{}{"task": "feeding", "status": "done"}},
	"GET /api/v1/customers":                      {path: "/api/v1/customers?page=1&page_size=100&keyword=" + victimMarker, kind: "read"},
	"GET /api/v1/customers/:id":                  {path: "/api/v1/customers/{customer}", kind: "deny"},
	"POST /api/v1/customers/:id/wallet":          {path: "/api/v1/customers/{customer}/wallet", kind: "deny", body: map[string]interface{}{"amount": 100}},
	"PUT /api/v1/customers/:id/wallet":           {path: "/api/v1/customers/{customer}/wallet", kind: "deny", body: map[string]interface{}{"amount": -100, "remark": "x"}},
	"GET /api/v1/customers/:id/pets":             {path: "/api/v1/customers/{customer}/pets", kind: "deny-or-empty"},
	"POST /api/v1/pets":                          {path: "/api/v1/pets", kind: "deny", body: map[string]interface{}{"customer_id": "{customer}", "name": "入侵宠物"}},
	"GET /api/v1/pets/:id":                       {path: "/api/v1/pets/{pet}", kind: "deny"},
	"GET /api/v1/pets/:id/consumption":           {path: "/api/v1/pets/{pet}/consumption", kind: "deny-or-empty"},
	"POST /api/v1/pets/:id/health":               {path: "/api/v1/pets/{pet}/health", kind: "deny", body: map[string]interface{}{"type": "vaccine", "title": "x", "performed_at": "2030-01-01"}},
	"POST /api/v1/pets/:id/weights":              {path: "/api/v1/pets/{pet}/weights", kind: "deny", body: map[string]interface{}{"weight_g": 1000, "recorded_at": "2030-01-01"}},
	"POST /api/v1/inventory/sale-out":            {path: "/api/v1/inventory/sale-out", kind: "deny", body: map[string]interface{}{"product_id": "{product}", "quantity": 1}},
	"POST /api/v1/inventory/purchase-in":         {path: "/api/v1/inventory/purchase-in", kind: "deny", body: map[string]interface{}{"product_id": "{product}", "quantity": 1}},
	"POST /api/v1/inventory/adjust":              {path: "/api/v1/inventory/adjust", kind: "deny", body: map[string]interface{}{"product_id": "{product}", "delta": 5, "remark": "x"}},
	"GET /api/v1/inventory/alerts":               {path: "/api/v1/inventory/alerts", kind: "read"},
	"GET /api/v1/inventory/products":             {path: "/api/v1/inventory/products", kind: "read"},
	"POST /api/v1/notifications/send":            {path: "/api/v1/notifications/send", kind: "deny", body: map[string]interface{}{"template_code": "appointment_reminder", "channel": "in_app", "customer_id": "{customer}"}},
	"GET /api/v1/settings":                       {path: "/api/v1/settings", kind: "read"},
	"GET /api/v1/settings/:key":                  {path: "/api/v1/settings/isolation.marker", kind: "deny-or-empty"},
	"PUT /api/v1/settings/:key":                  {path: "/api/v1/settings/isolation.marker", kind: "own", body: map[string]interface{}{"value": "乙方自己的值"}},
	"GET /api/v1/integrations":                   {path: "/api/v1/integrations", kind: "read"},
	"PUT /api/v1/integrations/:kind":             {path: "/api/v1/integrations/wechat_mini", kind: "own", body: map[string]interface{}{"app_id": "{ownAppID}", "secret": "attacker-secret"}},
	"GET /api/v1/stores":                         {path: "/api/v1/stores", kind: "read", ownTable: "stores"},
	"POST /api/v1/stores":                        {path: "/api/v1/stores", kind: "own", ownTable: "stores", body: map[string]interface{}{"code": "B2", "name": "乙方新店"}},
	"PUT /api/v1/stores/:id":                     {path: "/api/v1/stores/{store}", kind: "deny", body: map[string]interface{}{"name": "被改名", "status": 2}},
	"GET /api/v1/roles":                          {path: "/api/v1/roles", kind: "read"},
	"GET /api/v1/staff":                          {path: "/api/v1/staff", kind: "read", ownTable: "users"},
	"POST /api/v1/staff":                         {path: "/api/v1/staff", kind: "deny", body: map[string]interface{}{"username": "intruder", "password": "intruder-pw", "roles": []interface{}{map[string]interface{}{"store_id": "{store}", "role": "super_admin"}}}},
	"PUT /api/v1/staff/:id":                      {path: "/api/v1/staff/{user}", kind: "deny", body: map[string]interface{}{"display_name": "被改名", "status": 2}},
	"PUT /api/v1/staff/:id/roles":                {path: "/api/v1/staff/{user}/roles", kind: "deny", body: map[string]interface{}{"roles": []interface{}{map[string]interface{}{"store_id": "{store}", "role": "staff"}}}},
	"POST /api/v1/staff/:id/reset-password":      {path: "/api/v1/staff/{user}/reset-password", kind: "deny", body: map[string]interface{}{"password": "taken-over"}},
	"GET /api/v1/settlements":                    {path: "/api/v1/settlements?page=1&page_size=100", kind: "read"},
	"POST /api/v1/settlements":                   {path: "/api/v1/settlements", kind: "deny", body: map[string]interface{}{"customer_id": "{customer}", "biz_type": "retail", "items": []interface{}{map[string]interface{}{"source_type": "product", "source_id": "{product}", "name": "x", "unit_price": 1000, "quantity": 1}}}},
	"POST /api/v1/settlements/:id/pay":           {path: "/api/v1/settlements/{settlement}/pay", kind: "deny", body: map[string]interface{}{"method": "cash", "amount": 1000}},
	"POST /api/v1/settlements/:id/refund":        {path: "/api/v1/settlements/{settlement}/refund", kind: "deny", body: map[string]interface{}{"reason": "x"}},
	"POST /api/v1/settlements/:id/void":          {path: "/api/v1/settlements/{settlement}/void", kind: "deny"},
}

// Routes checked elsewhere: login and token routes (tenant_integration_test.go)
// the mini-program, which is not a staff API (TestIntegrationWxTenants), and
// the official accounts' signed callbacks (TestIntegrationWechatNotifications).
func skipIsolationRoute(path string) bool {
	return !strings.HasPrefix(path, "/api/v1/") ||
		strings.HasPrefix(path, "/api/v1/auth/") ||
		strings.HasPrefix(path, "/api/v1/wx/") ||
		strings.HasPrefix(path, "/api/v1/wechat-mp/")
}

func (v victimIDs) fill(s string) string {
	r := strings.NewReplacer("{ownAppID}", fmt.Sprintf("wxB%d", v.customer),
		"{store}", fmt.Sprint(testStoreID), "{user}", fmt.Sprint(testAdminID),
		"{customer}", fmt.Sprint(v.customer), "{pet}", fmt.Sprint(v.pet),
		"{product}", fmt.Sprint(v.product), "{station}", fmt.Sprint(v.station),
		"{room}", fmt.Sprint(v.room), "{appt}", fmt.Sprint(v.appt),
		"{boarding}", fmt.Sprint(v.boarding), "{settlement}", fmt.Sprint(v.settlement))
	return r.Replace(s)
}

// fillBody replaces placeholders; a value that is exactly an ID placeholder
// becomes a number.
func (v victimIDs) fillBody(in interface{}) interface{} {
	switch x := in.(type) {
	case map[string]interface{}:
		out := map[string]interface{}{}
		for k, val := range x {
			out[k] = v.fillBody(val)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, val := range x {
			out[i] = v.fillBody(val)
		}
		return out
	case string:
		if strings.HasPrefix(x, "{") && strings.HasSuffix(x, "}") {
			filled := v.fill(x)
			if n, err := strconv.ParseInt(filled, 10, 64); err == nil {
				return n
			}
			return filled
		}
		return x
	}
	return in
}

// setupVictim creates the default tenant's rows through its own admin.
func setupVictim(t *testing.T, e *testEnv) victimIDs {
	t.Helper()
	var v victimIDs
	v.customer = e.newCustomer(t, 50000)
	e.db.Exec(`UPDATE customers SET name = ? WHERE id = ?`, victimMarker+"客户", v.customer)
	e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (1, ?, ?) RETURNING id`, v.customer, victimMarker+"宠物").Scan(&v.pet)
	v.product = e.newProduct(t, 10)
	e.db.Exec(`UPDATE products SET name = ? WHERE id = ?`, victimMarker+"商品", v.product)
	v.station = e.newStation(t)
	e.db.Exec(`UPDATE stations SET name = ? WHERE id = ?`, victimMarker+"工位", v.station)
	e.db.Raw(`INSERT INTO boarding_rooms (tenant_id, store_id, room_type_id, code, status)
		SELECT tenant_id, ?, id, ?, 'free' FROM room_types WHERE store_id = ? ORDER BY id LIMIT 1 RETURNING id`,
		testStoreID, fmt.Sprintf("V%d", time.Now().UnixNano()%1_000_000), testStoreID).Scan(&v.room)
	e.db.Exec(`INSERT INTO system_settings (tenant_id, store_id, key, value) VALUES (1, NULL, 'isolation.marker', ?)
		ON CONFLICT DO NOTHING`, `"`+victimMarker+`"`)

	id := func(what string, code int, resp map[string]interface{}) int64 {
		if code/100 != 2 {
			t.Fatalf("victim %s: %d %v", what, code, resp)
		}
		return int64(resp["data"].(map[string]interface{})["id"].(float64))
	}
	start := time.Date(2030, 1, 9, 2, 0, 0, 0, time.UTC).Add(time.Duration(time.Now().UnixNano()%50) * time.Hour)
	code, resp := e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"customer_id": v.customer, "pet_id": v.pet, "station_id": v.station, "scheduled_start": start,
		"items": []map[string]interface{}{{"service_offering_id": 1, "service_name": "洗护", "price": 8800, "duration_min": 30}},
	})
	v.appt = id("appointment", code, resp)
	code, resp = e.do(t, http.MethodPost, "/api/v1/boarding-orders/check-in", map[string]interface{}{
		"customer_id": v.customer, "pet_id": v.pet, "room_id": v.room, "room_type_code": "small", "price_per_night": 8800,
		"planned_check_in": time.Now().UTC(), "planned_check_out": time.Now().UTC().Add(48 * time.Hour),
	})
	v.boarding = id("check-in", code, resp)
	v.settlement = e.createSettlement(t, map[string]interface{}{
		"customer_id": v.customer, "biz_type": "retail",
		"items": []map[string]interface{}{{"source_type": "product", "source_id": v.product, "name": "x", "unit_price": 1000, "quantity": 1}},
	})
	// The official-account kind, so that mini-program logins at the default
	// tenant's stores (other tests) are not affected.
	if code, resp := e.do(t, http.MethodPut, "/api/v1/integrations/wechat_mp",
		map[string]interface{}{"app_id": "wx" + victimMarker, "secret": "victim-secret"}); code != http.StatusOK {
		t.Fatalf("victim integration: %d %v", code, resp)
	}
	e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/pets/%d/health", v.pet),
		map[string]interface{}{"type": "vaccine", "title": victimMarker + "疫苗", "performed_at": "2029-12-01"})
	return v
}

// victimSnapshot is everything an attack could change about the victim.
func victimSnapshot(t *testing.T, e *testEnv, v victimIDs) string {
	t.Helper()
	var parts []string
	for _, q := range []string{
		`SELECT row_to_json(x)::text FROM customers x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM users x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM stores x WHERE id = ?`,
		`SELECT (SELECT string_agg(store_id || ':' || role_id, ',' ORDER BY store_id) FROM user_store_roles x WHERE user_id = ?)`,
		`SELECT row_to_json(x)::text FROM pets x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM products x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM inventory x WHERE product_id = ?`,
		`SELECT row_to_json(x)::text FROM appointments x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM boarding_orders x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM boarding_rooms x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM settlements x WHERE id = ?`,
		`SELECT row_to_json(x)::text FROM tenant_integrations x WHERE tenant_id = 1 AND kind = 'wechat_mp' AND ? > 0`,
		`SELECT value::text FROM system_settings WHERE tenant_id = 1 AND store_id IS NULL AND key = 'isolation.marker' AND ? > 0`,
	} {
		ids := map[string]int64{"customers": v.customer, "pets": v.pet, "products": v.product, "inventory": v.product,
			"appointments": v.appt, "boarding_orders": v.boarding, "boarding_rooms": v.room, "settlements": v.settlement, "system_settings": 1, "tenant_integrations": 1,
			"users": testAdminID, "stores": testStoreID, "user_store_roles": testAdminID}
		var arg int64
		for table, id := range ids {
			if strings.Contains(q, " "+table+" ") {
				arg = id
			}
		}
		var s string
		e.db.Raw(q, arg).Scan(&s)
		parts = append(parts, s)
	}
	for _, q := range []string{
		`SELECT count(*) FROM wallet_transactions WHERE customer_id = ?`,
		`SELECT count(*) FROM points_transactions WHERE customer_id = ?`,
		`SELECT count(*) FROM pet_health_records WHERE pet_id = ?`,
		`SELECT count(*) FROM pet_weight_records WHERE pet_id = ?`,
		`SELECT count(*) FROM stock_transactions WHERE product_id = ?`,
		`SELECT count(*) FROM boarding_care_logs WHERE boarding_order_id = ?`,
		`SELECT count(*) FROM payments WHERE settlement_id = ?`,
		`SELECT count(*) FROM notification_logs WHERE customer_id = ?`,
	} {
		arg := map[string]int64{"customer": v.customer, "pet": v.pet, "product": v.product, "boarding": v.boarding, "settlement": v.settlement}
		var a int64
		switch {
		case strings.Contains(q, "customer_id"):
			a = arg["customer"]
		case strings.Contains(q, "pet_id"):
			a = arg["pet"]
		case strings.Contains(q, "product_id"):
			a = arg["product"]
		case strings.Contains(q, "boarding_order_id"):
			a = arg["boarding"]
		default:
			a = arg["settlement"]
		}
		parts = append(parts, fmt.Sprint(e.scalar(t, q, a)))
	}
	return strings.Join(parts, "\n")
}

// leaks reports victim data in a response: the marker text, or a victim ID
// under an id-like key.
func leaks(raw string, v victimIDs) string {
	if strings.Contains(raw, victimMarker) {
		return "victim marker text"
	}
	ids := map[float64]string{}
	for name, id := range map[string]int64{"customer": v.customer, "pet": v.pet, "product": v.product, "station": v.station,
		"room": v.room, "appt": v.appt, "boarding": v.boarding, "settlement": v.settlement} {
		ids[float64(id)] = name
	}
	var walk func(key string, x interface{}) string
	walk = func(key string, x interface{}) string {
		switch y := x.(type) {
		case map[string]interface{}:
			for k, val := range y {
				if r := walk(k, val); r != "" {
					return r
				}
			}
		case []interface{}:
			for _, val := range y {
				if r := walk(key, val); r != "" {
					return r
				}
			}
		case float64:
			if (key == "id" || strings.HasSuffix(key, "_id")) && ids[y] != "" {
				return fmt.Sprintf("victim %s id under %q", ids[y], key)
			}
		}
		return ""
	}
	var body interface{}
	_ = json.Unmarshal([]byte(raw), &body)
	return walk("", body)
}

func isEmptyData(resp map[string]interface{}) bool {
	switch d := resp["data"].(type) {
	case nil:
		return true
	case []interface{}:
		return len(d) == 0
	case map[string]interface{}:
		for _, k := range []string{"list", "items", "slots", "records"} {
			if l, ok := d[k].([]interface{}); ok {
				return len(l) == 0
			}
		}
		return len(d) == 0
	}
	return false
}

// newAttacker creates a second tenant with one store and a super_admin,
// logs in and returns the access token and store ID.
func newAttacker(t *testing.T, e *testEnv) (string, int64) {
	t.Helper()
	code := fmt.Sprintf("atk%d", time.Now().UnixNano()%1_000_000_000)
	hash, _ := bcrypt.GenerateFromPassword([]byte("attacker-pw"), bcrypt.MinCost)
	var tenantID, storeID, userID int64
	e.db.Raw(`INSERT INTO tenants (code, name) VALUES (?, '乙方') RETURNING id`, code).Scan(&tenantID)
	e.db.Raw(`INSERT INTO stores (tenant_id, code, name) VALUES (?, 'B1', '乙方门店') RETURNING id`, tenantID).Scan(&storeID)
	e.db.Exec(`INSERT INTO membership_tiers (tenant_id, code, name) VALUES (?, 'normal', '普通会员')`, tenantID)
	e.db.Raw(`INSERT INTO users (tenant_id, username, password_hash, display_name) VALUES (?, 'admin', ?, '乙方管理员') RETURNING id`,
		tenantID, string(hash)).Scan(&userID)
	e.db.Exec(`INSERT INTO user_store_roles (tenant_id, user_id, store_id, role_id)
		SELECT ?, ?, ?, id FROM roles WHERE code = 'super_admin'`, tenantID, userID, storeID)
	status, resp := e.call(t, http.MethodPost, "/api/v1/auth/login", "", "",
		map[string]string{"tenant_code": code, "username": "admin", "password": "attacker-pw"})
	if status != http.StatusOK {
		t.Fatalf("attacker login: %d %v", status, resp)
	}
	return resp["data"].(map[string]interface{})["access"].(string), storeID
}

func TestIntegrationTenantIsolation(t *testing.T) {
	e := newTestEnv(t)

	// Every staff route must be classified.
	var missing []string
	for _, r := range e.router.Routes() {
		key := r.Method + " " + r.Path
		if !skipIsolationRoute(r.Path) {
			if _, ok := isolationCases[key]; !ok {
				missing = append(missing, key)
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("routes without an isolation case (add them to isolationCases):\n%s", strings.Join(missing, "\n"))
	}

	v := setupVictim(t, e)
	token, store := newAttacker(t, e)
	before := victimSnapshot(t, e, v)

	keys := make([]string, 0, len(isolationCases))
	for k := range isolationCases {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		c := isolationCases[key]
		method := strings.SplitN(key, " ", 2)[0]
		var body interface{}
		if c.body != nil {
			body = v.fillBody(c.body)
		}
		// Each route both on the attacker's store and on "all stores".
		for _, scope := range []string{fmt.Sprint(store), "*"} {
			status, resp := e.call(t, method, v.fill(c.path), token, scope, body)
			raw, _ := json.Marshal(resp)
			ok := status/100 == 2
			switch c.kind {
			case "read":
				if !ok && !(c.oneStoreOnly && scope == "*") {
					t.Errorf("%s [store %s]: status %d %s", key, scope, status, raw)
				}
			case "deny":
				if ok {
					t.Errorf("%s [store %s]: victim's row accepted: %d %s", key, scope, status, raw)
				}
			case "deny-or-empty":
				if ok && !isEmptyData(resp) {
					t.Errorf("%s [store %s]: victim's data returned: %s", key, scope, raw)
				}
			}
			if c.ownTable != "" {
				if ok {
					if strings.Contains(string(raw), victimMarker) {
						t.Errorf("%s [store %s]: leaks victim marker text: %s", key, scope, raw)
					}
					items, _ := resp["data"].([]interface{})
					if one, isObject := resp["data"].(map[string]interface{}); isObject {
						items = []interface{}{one}
					}
					for _, item := range items {
						id := int64(item.(map[string]interface{})["id"].(float64))
						if tenant := e.scalar(t, fmt.Sprintf(`SELECT tenant_id FROM %s WHERE id = ?`, c.ownTable), id); tenant == 1 {
							t.Errorf("%s [store %s]: lists the victim's %s %d", key, scope, c.ownTable, id)
						}
					}
				}
			} else if c.kind == "own" {
				// A write to the caller's own tenant: what it returns is the
				// caller's own; the victim snapshot below checks the victim.
				if ok && strings.Contains(string(raw), victimMarker) {
					t.Errorf("%s [store %s]: leaks victim marker text: %s", key, scope, raw)
				}
			} else if why := leaks(string(raw), v); why != "" && ok {
				t.Errorf("%s [store %s]: leaks %s: %s", key, scope, why, raw)
			}
		}
	}

	if after := victimSnapshot(t, e, v); after != before {
		t.Errorf("victim data changed:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	// Nothing in the attacker's tenant may point at the victim's rows.
	for _, ref := range []struct {
		col string
		id  int64
	}{{"customer_id", v.customer}, {"pet_id", v.pet}, {"product_id", v.product}, {"station_id", v.station}, {"room_id", v.room}} {
		var tables []string
		e.db.Raw(`SELECT c.table_name FROM information_schema.columns c
			JOIN information_schema.columns t ON t.table_name = c.table_name AND t.column_name = 'tenant_id' AND t.table_schema = 'public'
			WHERE c.table_schema = 'public' AND c.column_name = ?`, ref.col).Scan(&tables)
		for _, table := range tables {
			n := e.scalar(t, fmt.Sprintf(`SELECT count(*) FROM %s WHERE tenant_id <> 1 AND %s = ?`, table, ref.col), ref.id)
			if n != 0 {
				t.Errorf("%d row(s) of another tenant in %s point at the victim's %s %d", n, table, ref.col, ref.id)
			}
		}
	}
}

// TestIntegrationWxTenants: the mini-program takes the tenant from the store.
// One openid is a separate customer in each tenant, and a customer token
// works only at stores of its own tenant.
func TestIntegrationWxTenants(t *testing.T) {
	e := newTestEnv(t)
	_, otherStore := newAttacker(t, e)
	openid := fmt.Sprintf("wx-it-%d", time.Now().UnixNano())

	login := func(store int64) (int64, string) {
		status, resp := e.call(t, http.MethodPost, "/api/v1/wx/auth/login", "", "",
			map[string]interface{}{"code": openid, "store_id": store})
		if status != http.StatusOK {
			t.Fatalf("wx login at store %d: %d %v", store, status, resp)
		}
		d := resp["data"].(map[string]interface{})
		return int64(d["customer_id"].(float64)), d["token"].(string)
	}
	mine, myToken := login(testStoreID)
	theirs, _ := login(otherStore)
	if mine == theirs {
		t.Fatal("one openid became one customer across two tenants")
	}
	again, _ := login(testStoreID)
	if again != mine {
		t.Fatalf("second login created customer %d, want existing %d", again, mine)
	}
	if got := e.scalar(t, `SELECT tenant_id FROM customers WHERE id = ?`, theirs); got == 1 {
		t.Fatal("customer of the second tenant was created in the default tenant")
	}

	var pet int64
	e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (1, ?, '小程序宠物') RETURNING id`, mine).Scan(&pet)
	status, resp := e.call(t, http.MethodPost, "/api/v1/wx/appointments", myToken, "", map[string]interface{}{
		"store_id": otherStore, "pet_id": pet, "service_offering_id": 1, "scheduled_start": "2030-03-01T02:00:00Z",
	})
	if status != http.StatusNotFound {
		t.Fatalf("booking at another tenant's store: %d %v", status, resp)
	}
	if status, resp := e.call(t, http.MethodGet, fmt.Sprintf("/api/v1/wx/service-offerings?store_id=%d", otherStore), "", "", nil); status != http.StatusOK || !isEmptyData(resp) {
		t.Fatalf("offerings of the new tenant's store: %d %v", status, resp)
	}
}
