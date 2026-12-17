package router

// Integration tests against a real PostgreSQL database with the migrations
// and seed data applied. They are skipped unless PAWPRINT_TEST_DSN is set:
//
//	PAWPRINT_TEST_DSN='host=... dbname=... sslmode=disable' go test ./internal/router/
//
// They exercise row locks and transactions, which the unit-test fakes cannot.
// Each test creates its own rows, so they can run against the same database.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"pawprint/backend/internal/config"
	"pawprint/backend/internal/module/auth"
)

const (
	testAccessSecret = "integration-access-secret-32chars!!"
	testStoreID      = int64(1)
	testAdminID      = int64(1) // seed super_admin in store 1
)

type testEnv struct {
	db     *gorm.DB // fixtures: bypasses row-level security
	appDB  *gorm.DB // what the router uses
	router *gin.Engine
	token  string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	return newTestEnvWith(t, nil)
}

// testSecretKey encrypts tenant secrets in tests (32 bytes, base64).
const testSecretKey = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="

// newTestEnvWith lets a test adjust the configuration before the router is built.
func newTestEnvWith(t *testing.T, adjust func(*config.Config)) *testEnv {
	t.Helper()
	dsn := os.Getenv("PAWPRINT_TEST_DSN")
	if dsn == "" {
		t.Skip("PAWPRINT_TEST_DSN not set")
	}
	// The router connects as PAWPRINT_TEST_DSN's role, which row-level
	// security binds (TestIntegrationRowLevelSecurity insists on that).
	// Test fixtures are written and checked over a second connection that
	// bypasses RLS, like a background job would.
	appDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	db, err := gorm.Open(postgres.Open(withBypass(dsn)), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		DB:       config.DBConfig{DSN: dsn},
		Redis:    config.RedisConfig{Addr: "127.0.0.1:1"}, // unused: no Idempotency-Key, no login calls
		JWT:      config.JWTConfig{AccessSecret: testAccessSecret, RefreshSecret: "integration-refresh-secret-32chars!"},
		Timezone: "Asia/Shanghai",

		DefaultTenantCode: "default",
		TenantSecretKey:   testSecretKey,
	}
	if adjust != nil {
		adjust(cfg)
	}
	claims := auth.AccessClaims{
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		UserID:           testAdminID,
		TenantID:         1, // the default tenant from migration 000004
		StoreID:          testStoreID,
		Role:             "super_admin",
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(testAccessSecret))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return &testEnv{db: db, appDB: appDB, router: Setup(appDB, cfg), token: token}
}

func (e *testEnv) do(t *testing.T, method, path string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.token)
	req.Header.Set("X-Store-Id", fmt.Sprint(testStoreID))
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	var out map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (e *testEnv) scalar(t *testing.T, query string, args ...interface{}) int64 {
	t.Helper()
	var v int64
	if err := e.db.Raw(query, args...).Scan(&v).Error; err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return v
}

// newCustomer inserts a customer with the given wallet balance.
func (e *testEnv) newCustomer(t *testing.T, wallet int64) int64 {
	t.Helper()
	phone := fmt.Sprintf("it%d", time.Now().UnixNano()%1_000_000_000_000)
	var id int64
	err := e.db.Raw(`INSERT INTO customers (tenant_id, name, phone, tier_id, wallet_balance, register_store_id)
		VALUES (1, '集成测试', ?, 1, ?, ?) RETURNING id`, phone, wallet, testStoreID).Scan(&id).Error
	if err != nil {
		t.Fatalf("insert customer: %v", err)
	}
	return id
}

// newProduct inserts a product with the given stock in the test store.
func (e *testEnv) newProduct(t *testing.T, stock int) int64 {
	t.Helper()
	var id int64
	err := e.db.Raw(`INSERT INTO products (tenant_id, sku, name, price) VALUES (1, ?, '集成测试商品', 1000) RETURNING id`,
		fmt.Sprintf("IT%d", time.Now().UnixNano())).Scan(&id).Error
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}
	if err := e.db.Exec(`INSERT INTO inventory (tenant_id, store_id, product_id, quantity) VALUES (1, ?, ?, ?)`,
		testStoreID, id, stock).Error; err != nil {
		t.Fatalf("insert inventory: %v", err)
	}
	return id
}

func (e *testEnv) createSettlement(t *testing.T, body map[string]interface{}) int64 {
	t.Helper()
	code, resp := e.do(t, http.MethodPost, "/api/v1/settlements", body)
	if code != http.StatusCreated {
		t.Fatalf("create settlement: %d %v", code, resp)
	}
	return int64(resp["data"].(map[string]interface{})["id"].(float64))
}

func TestIntegrationConcurrentWalletPayChargesOnce(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 100000)
	id := e.createSettlement(t, map[string]interface{}{
		"customer_id": customer, "biz_type": "service",
		"items": []map[string]interface{}{{"source_type": "appointment", "name": "洗护", "unit_price": 20000, "quantity": 1}},
	})

	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/pay", id),
				map[string]interface{}{"method": "wallet", "amount": 20000})
		}(i)
	}
	wg.Wait()

	ok := 0
	for _, c := range codes {
		if c == http.StatusOK {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("successful pays = %d, want 1 (codes %v)", ok, codes)
	}
	if got := e.scalar(t, `SELECT wallet_balance FROM customers WHERE id = ?`, customer); got != 80000 {
		t.Fatalf("wallet = %d, want 80000", got)
	}
	if got := e.scalar(t, `SELECT count(*) FROM payments WHERE settlement_id = ?`, id); got != 1 {
		t.Fatalf("payments = %d, want 1", got)
	}
	if got := e.scalar(t, `SELECT count(*) FROM wallet_transactions WHERE customer_id = ?`, customer); got != 1 {
		t.Fatalf("wallet txs = %d, want 1", got)
	}
}

func TestIntegrationFailedPayRollsBackEverything(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 100000)
	inStock := e.newProduct(t, 10)
	outOfStock := e.newProduct(t, 0)
	id := e.createSettlement(t, map[string]interface{}{
		"customer_id": customer, "biz_type": "retail",
		"items": []map[string]interface{}{
			{"source_type": "product", "source_id": inStock, "name": "有货", "unit_price": 1000, "quantity": 2},
			{"source_type": "product", "source_id": outOfStock, "name": "缺货", "unit_price": 1000, "quantity": 1},
		},
	})

	code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/pay", id),
		map[string]interface{}{"method": "wallet", "amount": 3000})
	if code == http.StatusOK {
		t.Fatalf("pay should fail on insufficient stock: %v", resp)
	}
	if got := e.scalar(t, `SELECT wallet_balance FROM customers WHERE id = ?`, customer); got != 100000 {
		t.Fatalf("wallet = %d, want 100000 (rolled back)", got)
	}
	if got := e.scalar(t, `SELECT quantity FROM inventory WHERE store_id = ? AND product_id = ?`, testStoreID, inStock); got != 10 {
		t.Fatalf("stock of first product = %d, want 10 (rolled back)", got)
	}
	var status string
	e.db.Raw(`SELECT status FROM settlements WHERE id = ?`, id).Scan(&status)
	if status != "unpaid" {
		t.Fatalf("status = %s, want unpaid", status)
	}
	if got := e.scalar(t, `SELECT count(*) FROM wallet_transactions WHERE customer_id = ?`, customer); got != 0 {
		t.Fatalf("wallet txs = %d, want 0", got)
	}
}

func TestIntegrationWalletRefundRestoresBalance(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 50000)
	id := e.createSettlement(t, map[string]interface{}{
		"customer_id": customer, "biz_type": "service",
		"items": []map[string]interface{}{{"source_type": "appointment", "name": "洗护", "unit_price": 20000}},
	})
	if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/pay", id),
		map[string]interface{}{"method": "wallet", "amount": 20000}); code != http.StatusOK {
		t.Fatalf("pay: %d %v", code, resp)
	}
	if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/refund", id),
		map[string]interface{}{"reason": "顾客要求退款"}); code != http.StatusOK {
		t.Fatalf("refund: %d %v", code, resp)
	}
	if got := e.scalar(t, `SELECT wallet_balance FROM customers WHERE id = ?`, customer); got != 50000 {
		t.Fatalf("wallet = %d, want 50000 after refund", got)
	}
	if got := e.scalar(t, `SELECT count(*) FROM wallet_transactions WHERE customer_id = ? AND type = 'refund' AND amount = 20000`, customer); got != 1 {
		t.Fatalf("refund wallet txs = %d, want 1", got)
	}

	reversal := e.scalar(t, `SELECT id FROM settlements WHERE customer_id = ? AND paid_amount = -20000`, customer)
	if code, _ := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/refund", reversal),
		map[string]interface{}{"reason": "再退一次"}); code == http.StatusOK {
		t.Fatal("refunding the red-ink reversal must fail")
	}
	if got := e.scalar(t, `SELECT wallet_balance FROM customers WHERE id = ?`, customer); got != 50000 {
		t.Fatalf("wallet = %d after reversal refund attempt, want 50000", got)
	}
}

func TestIntegrationPayRejectsWrongAmount(t *testing.T) {
	e := newTestEnv(t)
	id := e.createSettlement(t, map[string]interface{}{
		"biz_type": "service",
		"items":    []map[string]interface{}{{"source_type": "appointment", "name": "洗护", "unit_price": 30000}},
	})
	code, _ := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/settlements/%d/pay", id),
		map[string]interface{}{"method": "cash", "amount": 1})
	if code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", code)
	}
}

func TestIntegrationConcurrentRechargesAreNotLost(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 0)

	const n = 20
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/customers/%d/wallet", customer),
				map[string]interface{}{"amount": 100}); code != http.StatusOK {
				t.Errorf("recharge: %d %v", code, resp)
			}
		}()
	}
	wg.Wait()

	if got := e.scalar(t, `SELECT wallet_balance FROM customers WHERE id = ?`, customer); got != n*100 {
		t.Fatalf("wallet = %d, want %d", got, n*100)
	}
	// Each ledger row must record a distinct running balance.
	if got := e.scalar(t, `SELECT count(DISTINCT balance_after) FROM wallet_transactions WHERE customer_id = ?`, customer); got != n {
		t.Fatalf("distinct balance_after = %d, want %d", got, n)
	}
}

func TestIntegrationConcurrentCheckInTakesRoomOnce(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 0)
	var pet int64
	if err := e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (1, ?, '集成测试宠物') RETURNING id`, customer).Scan(&pet).Error; err != nil {
		t.Fatalf("insert pet: %v", err)
	}
	var room int64
	if err := e.db.Raw(`INSERT INTO boarding_rooms (tenant_id, store_id, room_type_id, code, status)
		SELECT tenant_id, ?, id, ?, 'free' FROM room_types WHERE store_id = ? ORDER BY id LIMIT 1 RETURNING id`,
		testStoreID, fmt.Sprintf("T%d", time.Now().UnixNano()%1_000_000), testStoreID).Scan(&room).Error; err != nil || room == 0 {
		t.Fatalf("insert room: %v (id %d)", err, room)
	}

	const n = 6
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = e.do(t, http.MethodPost, "/api/v1/boarding-orders/check-in", map[string]interface{}{
				"customer_id": customer, "pet_id": pet, "room_id": room, "room_type_code": "small",
				"price_per_night":  8800,
				"planned_check_in": time.Now().UTC(), "planned_check_out": time.Now().UTC().Add(48 * time.Hour),
			})
		}(i)
	}
	wg.Wait()

	created := 0
	for _, c := range codes {
		if c == http.StatusCreated {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("successful check-ins = %d, want 1 (codes %v)", created, codes)
	}
	if got := e.scalar(t, `SELECT count(*) FROM boarding_orders WHERE room_id = ?`, room); got != 1 {
		t.Fatalf("orders for room = %d, want 1", got)
	}
}

func TestIntegrationCheckOutCreatesOneSettlement(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 0)
	var pet int64
	e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (1, ?, '集成测试宠物') RETURNING id`, customer).Scan(&pet)
	var room int64
	e.db.Raw(`INSERT INTO boarding_rooms (tenant_id, store_id, room_type_id, code, status)
		SELECT tenant_id, ?, id, ?, 'free' FROM room_types WHERE store_id = ? ORDER BY id LIMIT 1 RETURNING id`,
		testStoreID, fmt.Sprintf("C%d", time.Now().UnixNano()%1_000_000), testStoreID).Scan(&room)

	code, resp := e.do(t, http.MethodPost, "/api/v1/boarding-orders/check-in", map[string]interface{}{
		"customer_id": customer, "pet_id": pet, "room_id": room, "room_type_code": "small", "price_per_night": 8800,
		"planned_check_in": time.Now().UTC(), "planned_check_out": time.Now().UTC().Add(48 * time.Hour),
	})
	if code != http.StatusCreated {
		t.Fatalf("check-in: %d %v", code, resp)
	}
	order := int64(resp["data"].(map[string]interface{})["id"].(float64))

	const n = 5
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/boarding-orders/%d/check-out", order), nil)
		}()
	}
	wg.Wait()

	if got := e.scalar(t, `SELECT count(*) FROM settlement_items WHERE source_type = 'boarding_order' AND source_id = ?`, order); got != 1 {
		t.Fatalf("boarding settlements = %d, want 1", got)
	}
	if got := e.scalar(t, `SELECT count(*) FROM settlements s WHERE s.customer_id = ? AND NOT EXISTS
		(SELECT 1 FROM settlement_items i WHERE i.settlement_id = s.id)`, customer); got != 0 {
		t.Fatalf("settlements without items = %d, want 0", got)
	}
}

func (e *testEnv) newStation(t *testing.T) int64 {
	t.Helper()
	var id int64
	if err := e.db.Raw(`INSERT INTO stations (tenant_id, store_id, name) VALUES (1, ?, '集成测试工位') RETURNING id`, testStoreID).Scan(&id).Error; err != nil {
		t.Fatalf("insert station: %v", err)
	}
	return id
}

func TestIntegrationAppointmentConflictWithoutScheduledEnd(t *testing.T) {
	e := newTestEnv(t)
	station := e.newStation(t)
	start := time.Date(2030, 1, 7, 2, 0, 0, 0, time.UTC) // 10:00 Asia/Shanghai
	item := []map[string]interface{}{{"service_offering_id": 1, "service_name": "洗护", "price": 8800, "duration_min": 60}}

	code, resp := e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"station_id": station, "scheduled_start": start, "items": item,
	})
	if code != http.StatusCreated {
		t.Fatalf("first booking: %d %v", code, resp)
	}
	// Overlaps 10:30-11:30 with no scheduled_end: must be rejected.
	code, resp = e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"station_id": station, "scheduled_start": start.Add(30 * time.Minute), "items": item,
	})
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("overlapping booking: %d %v, want 422", code, resp)
	}
	if got := e.scalar(t, `SELECT count(*) FROM appointments WHERE station_id = ?`, station); got != 1 {
		t.Fatalf("appointments on station = %d, want 1", got)
	}
}

func TestIntegrationAvailableSlotsFreeCancelledBooking(t *testing.T) {
	e := newTestEnv(t)
	station := e.newStation(t)
	start := time.Date(2030, 1, 8, 6, 0, 0, 0, time.UTC) // 14:00 Asia/Shanghai
	code, resp := e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"station_id": station, "scheduled_start": start,
		"items": []map[string]interface{}{{"service_offering_id": 1, "service_name": "洗护", "price": 8800, "duration_min": 30}},
	})
	if code != http.StatusCreated {
		t.Fatalf("booking: %d %v", code, resp)
	}
	id := int64(resp["data"].(map[string]interface{})["id"].(float64))

	slots := func() []interface{} {
		code, resp := e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/appointments/available-slots?station_id=%d&date=2030-01-08", station), nil)
		if code != http.StatusOK {
			t.Fatalf("slots: %d %v", code, resp)
		}
		list, _ := resp["data"].([]interface{})
		return list
	}
	has := func(list []interface{}, slot string) bool {
		for _, s := range list {
			if s == slot {
				return true
			}
		}
		return false
	}
	if has(slots(), "14:00-14:30") {
		t.Fatal("14:00-14:30 shown as free while booked")
	}
	if code, resp := e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/appointments/%d/cancel", id), map[string]interface{}{"reason": "顾客取消"}); code != http.StatusOK {
		t.Fatalf("cancel: %d %v", code, resp)
	}
	if !has(slots(), "14:00-14:30") {
		t.Fatal("14:00-14:30 still blocked after cancellation")
	}
}

func TestIntegrationConcurrentBookingsTakeStationOnce(t *testing.T) {
	e := newTestEnv(t)
	station := e.newStation(t)
	start := time.Date(2030, 1, 9, 2, 0, 0, 0, time.UTC)

	const n = 6
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
				"station_id": station, "scheduled_start": start.Add(time.Duration(i) * 10 * time.Minute),
				"items": []map[string]interface{}{{"service_offering_id": 1, "service_name": "洗护", "price": 8800, "duration_min": 60}},
			})
		}(i)
	}
	wg.Wait()

	if got := e.scalar(t, `SELECT count(*) FROM appointments WHERE station_id = ?`, station); got != 1 {
		t.Fatalf("overlapping appointments on station = %d, want 1 (codes %v)", got, codes)
	}
}

func TestIntegrationFailedAppointmentLeavesNoRow(t *testing.T) {
	e := newTestEnv(t)
	station := e.newStation(t)
	code, _ := e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"station_id": station, "scheduled_start": time.Date(2030, 1, 10, 2, 0, 0, 0, time.UTC),
		"items": []map[string]interface{}{{"service_offering_id": 999999, "service_name": "不存在", "price": 1, "duration_min": 30}},
	})
	if code < 400 {
		t.Fatalf("status = %d, want an error for a missing service offering", code)
	}
	if got := e.scalar(t, `SELECT count(*) FROM appointments WHERE station_id = ?`, station); got != 0 {
		t.Fatalf("appointments left behind = %d, want 0", got)
	}
}

func TestIntegrationAppointmentFormOptions(t *testing.T) {
	e := newTestEnv(t)
	code, resp := e.do(t, http.MethodGet, "/api/v1/appointments/service-offerings", nil)
	if code != http.StatusOK {
		t.Fatalf("service-offerings: %d %v", code, resp)
	}
	offerings, _ := resp["data"].([]interface{})
	if len(offerings) == 0 {
		t.Fatal("no service offerings for store 1")
	}
	first := offerings[0].(map[string]interface{})
	if first["name"] == "" || first["price"].(float64) <= 0 || first["duration_min"].(float64) <= 0 {
		t.Fatalf("offering = %v", first)
	}

	code, resp = e.do(t, http.MethodGet, "/api/v1/appointments/stations", nil)
	if code != http.StatusOK {
		t.Fatalf("stations: %d %v", code, resp)
	}
	if stations, _ := resp["data"].([]interface{}); len(stations) == 0 {
		t.Fatal("no stations for store 1")
	}
}

func TestIntegrationAppointmentPricedFromOffering(t *testing.T) {
	e := newTestEnv(t)
	station := e.newStation(t)
	customer := e.newCustomer(t, 0)
	var pet int64
	e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (1, ?, '集成测试宠物') RETURNING id`, customer).Scan(&pet)
	price := e.scalar(t, `SELECT price FROM service_offerings WHERE id = 1`)
	duration := e.scalar(t, `SELECT duration_min FROM service_offerings WHERE id = 1`)
	start := time.Date(2030, 2, 1, 2, 0, 0, 0, time.UTC)

	code, resp := e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"customer_id": customer, "pet_id": pet, "station_id": station, "scheduled_start": start,
		"total_amount": 1,
		"items":        []map[string]interface{}{{"service_offering_id": 1, "service_name": "假名字", "price": 1, "duration_min": 5}},
	})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, resp)
	}
	id := int64(resp["data"].(map[string]interface{})["id"].(float64))
	if got := e.scalar(t, `SELECT total_amount FROM appointments WHERE id = ?`, id); got != price {
		t.Fatalf("total_amount = %d, want offering price %d", got, price)
	}
	if got := e.scalar(t, `SELECT EXTRACT(EPOCH FROM scheduled_end - scheduled_start)::bigint / 60 FROM appointments WHERE id = ?`, id); got != duration {
		t.Fatalf("duration = %d min, want %d", got, duration)
	}
	if got := e.scalar(t, `SELECT price FROM appointment_items WHERE appointment_id = ?`, id); got != price {
		t.Fatalf("item price = %d, want %d", got, price)
	}

	other := e.newCustomer(t, 0)
	code, _ = e.do(t, http.MethodPost, "/api/v1/appointments", map[string]interface{}{
		"customer_id": other, "pet_id": pet, "station_id": station, "scheduled_start": start.Add(24 * time.Hour),
		"items": []map[string]interface{}{{"service_offering_id": 1}},
	})
	if code != http.StatusBadRequest {
		t.Fatalf("pet of another customer: status %d, want 400", code)
	}
}

func TestIntegrationAppointmentListShowsNames(t *testing.T) {
	e := newTestEnv(t)
	station := e.newStation(t)
	customer := e.newCustomer(t, 0)
	var pet int64
	e.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name) VALUES (1, ?, '列表测试宠物') RETURNING id`, customer).Scan(&pet)
	start := time.Date(2030, 3, 1, 2, 0, 0, 0, time.UTC)
	book := func(body map[string]interface{}) int64 {
		code, resp := e.do(t, http.MethodPost, "/api/v1/appointments", body)
		if code != http.StatusCreated {
			t.Fatalf("create: %d %v", code, resp)
		}
		return int64(resp["data"].(map[string]interface{})["id"].(float64))
	}
	member := book(map[string]interface{}{"customer_id": customer, "pet_id": pet, "station_id": station,
		"scheduled_start": start, "items": []map[string]interface{}{{"service_offering_id": 1}}})
	walkIn := book(map[string]interface{}{"contact_name": "散客王", "contact_phone": "13900003333", "station_id": station,
		"scheduled_start": start.Add(4 * time.Hour), "items": []map[string]interface{}{{"service_offering_id": 2}}})

	code, resp := e.do(t, http.MethodGet, "/api/v1/appointments?date_from=2030-03-01&date_to=2030-03-02&page_size=100", nil)
	if code != http.StatusOK {
		t.Fatalf("list: %d %v", code, resp)
	}
	byID := map[int64]map[string]interface{}{}
	for _, row := range resp["data"].(map[string]interface{})["list"].([]interface{}) {
		m := row.(map[string]interface{})
		byID[int64(m["id"].(float64))] = m
	}
	serviceName := func(id int64) string {
		var name string
		e.db.Raw(`SELECT s.name FROM service_offerings so JOIN services s ON s.id = so.service_id WHERE so.id = ?`, id).Scan(&name)
		return name
	}

	m, ok := byID[member]
	if !ok {
		t.Fatalf("member booking %d not listed", member)
	}
	if m["pet"].(map[string]interface{})["name"] != "列表测试宠物" || m["customer"].(map[string]interface{})["name"] != "集成测试" {
		t.Fatalf("member booking pet/customer = %v / %v", m["pet"], m["customer"])
	}
	if items := m["items"].([]interface{}); len(items) != 1 || items[0].(map[string]interface{})["service_name"] != serviceName(1) {
		t.Fatalf("member booking items = %v", m["items"])
	}

	w, ok := byID[walkIn]
	if !ok {
		t.Fatalf("walk-in booking %d not listed", walkIn)
	}
	if _, hasPet := w["pet"]; hasPet || w["customer"] != nil || w["contact_name"] != "散客王" {
		t.Fatalf("walk-in = pet %v, customer %v, contact %v", w["pet"], w["customer"], w["contact_name"])
	}
	if items := w["items"].([]interface{}); len(items) != 1 || items[0].(map[string]interface{})["service_name"] != serviceName(2) {
		t.Fatalf("walk-in items = %v", w["items"])
	}

	code, resp = e.do(t, http.MethodGet, fmt.Sprintf("/api/v1/appointments/%d", member), nil)
	if code != http.StatusOK || resp["data"].(map[string]interface{})["pet"].(map[string]interface{})["name"] != "列表测试宠物" {
		t.Fatalf("get: %d %v", code, resp)
	}
}

func TestIntegrationPetDatesKeepTheirDay(t *testing.T) {
	e := newTestEnv(t)
	customer := e.newCustomer(t, 0)
	// The admin sends a date-only value as UTC midnight of that day.
	code, resp := e.do(t, http.MethodPost, "/api/v1/pets", map[string]interface{}{
		"customer_id": customer, "name": "日期测试", "species": 1, "birthday": "2020-05-01T00:00:00Z",
	})
	if code != http.StatusCreated {
		t.Fatalf("create pet: %d %v", code, resp)
	}
	pet := int64(resp["data"].(map[string]interface{})["id"].(float64))
	var birthday string
	e.db.Raw(`SELECT birthday::text FROM pets WHERE id = ?`, pet).Scan(&birthday)
	if birthday != "2020-05-01" {
		t.Fatalf("birthday = %s, want 2020-05-01", birthday)
	}

	code, resp = e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/pets/%d/weights", pet), map[string]interface{}{
		"weight_g": 5300, "recorded_at": "2030-01-07",
	})
	if code != http.StatusCreated {
		t.Fatalf("add weight: %d %v", code, resp)
	}
	var recorded string
	e.db.Raw(`SELECT recorded_at::text FROM pet_weight_records WHERE pet_id = ?`, pet).Scan(&recorded)
	if recorded != "2030-01-07" {
		t.Fatalf("recorded_at = %s, want 2030-01-07", recorded)
	}

	code, _ = e.do(t, http.MethodPost, fmt.Sprintf("/api/v1/pets/%d/weights", pet), map[string]interface{}{
		"weight_g": 5400, "recorded_at": "07/01/2030",
	})
	if code != http.StatusBadRequest {
		t.Fatalf("malformed recorded_at: status %d, want 400", code)
	}
}

func TestIntegrationFormPickers(t *testing.T) {
	e := newTestEnv(t)

	// Rooms: every room of the store, with its type and nightly price.
	code, resp := e.do(t, http.MethodGet, "/api/v1/boarding-orders/rooms", nil)
	if code != http.StatusOK {
		t.Fatalf("rooms: %d %v", code, resp)
	}
	rooms := resp["data"].([]interface{})
	if want := e.scalar(t, `SELECT count(*) FROM boarding_rooms WHERE store_id = ?`, testStoreID); int64(len(rooms)) != want {
		t.Fatalf("rooms = %d, want %d", len(rooms), want)
	}
	r := rooms[0].(map[string]interface{})
	if r["code"] == "" || r["room_type_name"] == "" || r["price_per_night"].(float64) <= 0 || r["status"] == "" {
		t.Fatalf("room = %v", r)
	}

	// Products: stocked products with name, price and quantity.
	code, resp = e.do(t, http.MethodGet, "/api/v1/inventory/products", nil)
	if code != http.StatusOK {
		t.Fatalf("products: %d %v", code, resp)
	}
	products := resp["data"].([]interface{})
	if want := e.scalar(t, `SELECT count(*) FROM inventory i JOIN products p ON p.id = i.product_id AND p.deleted_at IS NULL AND p.status = 1 WHERE i.store_id = ?`, testStoreID); int64(len(products)) != want || want == 0 {
		t.Fatalf("products = %d, want %d", len(products), want)
	}
	p := products[0].(map[string]interface{})
	if p["name"] == "" || p["product_id"].(float64) <= 0 {
		t.Fatalf("product = %v", p)
	}

	// Boarding orders carry customer, pet and room names.
	code, resp = e.do(t, http.MethodGet, "/api/v1/boarding-orders?page_size=100", nil)
	if code != http.StatusOK {
		t.Fatalf("boarding list: %d %v", code, resp)
	}
	list := resp["data"].(map[string]interface{})["list"].([]interface{})
	if len(list) == 0 {
		t.Fatal("no boarding orders in seed data")
	}
	o := list[0].(map[string]interface{})
	var customer, pet, room string
	e.db.Raw(`SELECT c.name FROM customers c WHERE c.id = ?`, int64(o["customer_id"].(float64))).Scan(&customer)
	e.db.Raw(`SELECT p.name FROM pets p WHERE p.id = ?`, int64(o["pet_id"].(float64))).Scan(&pet)
	if o["room_id"] != nil {
		e.db.Raw(`SELECT code FROM boarding_rooms WHERE id = ?`, int64(o["room_id"].(float64))).Scan(&room)
	}
	if o["customer_name"] != customer || o["pet_name"] != pet || o["room_code"] != room {
		t.Fatalf("order names = %v / %v / %v, want %s / %s / %s", o["customer_name"], o["pet_name"], o["room_code"], customer, pet, room)
	}
}

// withBypass adds app.rls_bypass=on to every connection of a DSN.
func withBypass(dsn string) string {
	if strings.Contains(dsn, "://") {
		sep := "?"
		if strings.Contains(dsn, "?") {
			sep = "&"
		}
		return dsn + sep + "options=" + url.QueryEscape("-c app.rls_bypass=on")
	}
	return dsn + " options='-c app.rls_bypass=on'"
}
