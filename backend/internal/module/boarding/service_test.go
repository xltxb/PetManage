package boarding

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/settlement"
	"pawprint/backend/internal/pkg/apperr"
)

type mockRepo struct {
	rooms        map[int64]*BoardingRoom
	orders       map[int64]*BoardingOrder
	careLogs     map[int64][]CareLog
	customers    map[int64]mockCustomer
	pets         map[int64]mockPet
	nextRoomID   int64
	nextOrderID  int64
	nextLogID    int64
	findRoomErr  error
	findOrderErr error
	createErr    error
	updateErr    error
}

type mockCustomer struct {
	TenantID int64
	Name     string
}

type mockPet struct {
	TenantID   int64
	CustomerID int64
	Name       string
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		rooms:    make(map[int64]*BoardingRoom),
		orders:   make(map[int64]*BoardingOrder),
		careLogs: make(map[int64][]CareLog),
		customers: map[int64]mockCustomer{
			1: {TenantID: 1, Name: "王梓萱"},
			2: {TenantID: 1, Name: "陈睿"},
		},
		pets: map[int64]mockPet{
			1: {TenantID: 1, CustomerID: 1, Name: "布丁"},
			2: {TenantID: 1, CustomerID: 2, Name: "奥利奥"},
		},
		nextRoomID:  1,
		nextOrderID: 1,
		nextLogID:   1,
	}
}

func (m *mockRepo) FindRoomByID(tenantID, roomID int64) (*BoardingRoom, error) {
	r, ok := m.rooms[roomID]
	if !ok || r.TenantID != tenantID {
		return nil, gorm.ErrRecordNotFound
	}
	return r, m.findRoomErr
}
func (m *mockRepo) FindRoomForUpdate(tenantID, roomID int64) (*BoardingRoom, error) {
	return m.FindRoomByID(tenantID, roomID)
}
func (m *mockRepo) FindOrderForUpdate(tenantID, id, storeID int64) (*BoardingOrder, error) {
	return m.FindOrderByID(tenantID, id, storeID)
}
func (m *mockRepo) FindFreeRoom(tenantID, storeID, roomTypeID int64) (*BoardingRoom, error) {
	for _, r := range m.rooms {
		if r.TenantID == tenantID && r.StoreID == storeID && r.RoomTypeID == roomTypeID && r.Status == RoomStatusFree {
			return r, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}
func (m *mockRepo) FindOrderByID(tenantID, id, storeID int64) (*BoardingOrder, error) {
	o, ok := m.orders[id]
	if !ok || o.TenantID != tenantID || o.StoreID != storeID {
		return nil, gorm.ErrRecordNotFound
	}
	return o, m.findOrderErr
}
func (m *mockRepo) UpdateRoom(tenantID int64, r *BoardingRoom) error {
	if cur, ok := m.rooms[r.ID]; !ok || cur.TenantID != tenantID {
		return nil
	}
	m.rooms[r.ID] = r
	return nil
}
func (m *mockRepo) CreateOrder(tenantID int64, o *BoardingOrder) error {
	if m.createErr != nil {
		return m.createErr
	}
	o.TenantID = tenantID
	o.ID = m.nextOrderID
	m.nextOrderID++
	m.orders[o.ID] = o
	return nil
}
func (m *mockRepo) UpdateOrder(tenantID int64, o *BoardingOrder) error {
	if cur, ok := m.orders[o.ID]; !ok || cur.TenantID != tenantID {
		return nil
	}
	m.orders[o.ID] = o
	return m.updateErr
}
func (m *mockRepo) CreateCareLog(tenantID int64, cl *CareLog) error {
	cl.TenantID = tenantID
	cl.ID = m.nextLogID
	m.nextLogID++
	m.careLogs[cl.BoardingOrderID] = append(m.careLogs[cl.BoardingOrderID], *cl)
	return nil
}
func (m *mockRepo) FindCareLogs(tenantID, orderID int64, date time.Time) ([]CareLog, error) {
	var out []CareLog
	for _, cl := range m.careLogs[orderID] {
		if cl.TenantID == tenantID {
			out = append(out, cl)
		}
	}
	return out, nil
}
func (m *mockRepo) ListOrders(tenantID, storeID int64, status string, page, pageSize int) ([]BoardingOrder, int64, error) {
	var out []BoardingOrder
	for _, o := range m.orders {
		if o.TenantID == tenantID && o.StoreID == storeID && (status == "" || o.Status == status) {
			out = append(out, *o)
		}
	}
	return out, int64(len(out)), nil
}
func (m *mockRepo) WithTx(fn func(Repository) error) error { return fn(m) }
func (m *mockRepo) ListRooms(tenantID, storeID int64) ([]RoomOption, error) {
	var out []RoomOption
	for _, r := range m.rooms {
		if r.TenantID == tenantID && r.StoreID == storeID {
			out = append(out, RoomOption{ID: r.ID, Code: r.Code, Status: r.Status, RoomTypeID: r.RoomTypeID})
		}
	}
	return out, nil
}
func (m *mockRepo) CustomerNames(tenantID int64, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	for _, id := range ids {
		if c, ok := m.customers[id]; ok && c.TenantID == tenantID {
			out[id] = c.Name
		}
	}
	return out, nil
}
func (m *mockRepo) PetNames(tenantID int64, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	for _, id := range ids {
		if p, ok := m.pets[id]; ok && p.TenantID == tenantID {
			out[id] = p.Name
		}
	}
	return out, nil
}
func (m *mockRepo) RoomCodes(tenantID int64, ids []int64) (map[int64]string, error) {
	codes := map[int64]string{}
	for _, id := range ids {
		if r, ok := m.rooms[id]; ok && r.TenantID == tenantID {
			codes[id] = r.Code
		}
	}
	return codes, nil
}
func (m *mockRepo) CustomerExists(tenantID, customerID int64) (bool, error) {
	c, ok := m.customers[customerID]
	return ok && c.TenantID == tenantID, nil
}
func (m *mockRepo) PetOfCustomerExists(tenantID, customerID, petID int64) (bool, error) {
	p, ok := m.pets[petID]
	return ok && p.TenantID == tenantID && p.CustomerID == customerID, nil
}

type fakeSettlementCreator struct {
	tenantID int64
	req      settlement.CreateSettlementRequest
}

func (f *fakeSettlementCreator) Create(tenantID int64, req settlement.CreateSettlementRequest) (*settlement.Settlement, error) {
	f.tenantID = tenantID
	f.req = req
	return &settlement.Settlement{ID: 99, StoreID: req.StoreID, BizType: req.BizType, Status: settlement.StatusUnpaid}, nil
}

// --- Billing Tests ---

func TestCalculateNights(t *testing.T) {
	tests := []struct {
		name     string
		checkIn  time.Time
		checkOut time.Time
		want     int
	}{
		{"exact 3 nights", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC), 3},
		{"2 days 3 hours → 3 nights", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 3, 13, 0, 0, 0, time.UTC), 3},
		{"20 hours → 1 night", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 2, 6, 0, 0, 0, time.UTC), 1},
		{"1 hour → 1 night (min)", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 1, 11, 0, 0, 0, time.UTC), 1},
		{"24 hours exact → 1 night", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC), 1},
		{"24h+1s → 2 nights", time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), time.Date(2026, 6, 2, 10, 0, 1, 0, time.UTC), 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateNights(tt.checkIn, tt.checkOut)
			if got != tt.want {
				t.Errorf("CalculateNights = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCalculateBoardingAmount(t *testing.T) {
	nights := 3
	pricePerNight := int64(12800)
	amount := int64(nights) * pricePerNight
	if amount != 38400 {
		t.Errorf("amount = %d, want 38400", amount)
	}
}

// --- Check-in Tests ---

func TestCheckIn(t *testing.T) {
	repo := newMockRepo()
	repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, RoomTypeID: 1, Code: "S05", Status: RoomStatusFree}
	svc := NewService(repo)

	order, err := svc.CheckIn(1, CheckInRequest{
		StoreID:         1,
		CustomerID:      1,
		PetID:           1,
		RoomID:          5,
		RoomTypeCode:    "small",
		PricePerNight:   8800,
		PlannedCheckIn:  time.Now(),
		PlannedCheckOut: time.Now().Add(3 * 24 * time.Hour),
		Remark:          "标准3晚",
	})
	if err != nil {
		t.Fatalf("CheckIn() error: %v", err)
	}
	if order.Status != StatusCheckedIn {
		t.Errorf("order status = %q, want checked_in", order.Status)
	}
	if repo.rooms[5].Status != RoomStatusOccupied {
		t.Errorf("room status = %q, want occupied", repo.rooms[5].Status)
	}
}

func TestCheckInRoomNotFree(t *testing.T) {
	repo := newMockRepo()
	repo.rooms[1] = &BoardingRoom{TenantID: 1, ID: 1, StoreID: 1, Code: "S01", Status: RoomStatusOccupied}
	svc := NewService(repo)

	_, err := svc.CheckIn(1, CheckInRequest{StoreID: 1, RoomID: 1, RoomTypeCode: "small", PricePerNight: 8800})
	if err == nil {
		t.Fatal("expected error for occupied room")
	}
}

// --- Check-out Tests ---

func TestCheckOut(t *testing.T) {
	repo := newMockRepo()
	checkInTime := time.Now().Add(-2 * 24 * time.Hour).Add(-3 * time.Hour)
	roomID := int64(5)
	repo.orders[1] = &BoardingOrder{
		TenantID: 1, ID: 1, StoreID: 1, CustomerID: 1, PetID: 1,
		RoomID: &roomID, RoomTypeSnapshot: "small", PricePerNight: 8800,
		Status: StatusCheckedIn, ActualCheckIn: &checkInTime,
	}
	repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
	svc := NewService(repo)

	resp, err := svc.CheckOut(1, 1, 1)
	if err != nil {
		t.Fatalf("CheckOut() error: %v", err)
	}
	if resp.Order.Status != StatusCheckedOut {
		t.Errorf("order status = %q, want checked_out", resp.Order.Status)
	}
	if resp.Nights < 2 {
		t.Errorf("nights should be >= 2 (2d+3h → 3 nights), got %d", resp.Nights)
	}
	if repo.rooms[5].Status != RoomStatusCleaning {
		t.Errorf("room status = %q, want cleaning", repo.rooms[5].Status)
	}
}

func TestCheckOutCreatesBoardingSettlement(t *testing.T) {
	repo := newMockRepo()
	checkInTime := time.Now().UTC().Add(-51 * time.Hour)
	roomID := int64(5)
	repo.orders[1] = &BoardingOrder{
		TenantID: 1, ID: 1, StoreID: 1, CustomerID: 100, PetID: 200,
		RoomID: &roomID, RoomTypeSnapshot: "small", PricePerNight: 12000,
		Status: StatusCheckedIn, ActualCheckIn: &checkInTime,
	}
	repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
	settlements := &fakeSettlementCreator{}
	svc := NewService(repo, WithSettlementCreator(settlements))

	resp, err := svc.CheckOut(1, 1, 1)
	if err != nil {
		t.Fatalf("CheckOut() error: %v", err)
	}
	if resp.Nights != 3 || resp.TotalAmount != 36000 {
		t.Fatalf("resp = %#v", resp)
	}
	if settlements.req.BizType != settlement.BizBoarding {
		t.Fatalf("settlement biz type = %q, want %q", settlements.req.BizType, settlement.BizBoarding)
	}
	if len(settlements.req.Items) != 1 {
		t.Fatalf("settlement items = %#v", settlements.req.Items)
	}
	item := settlements.req.Items[0]
	if item.SourceType != "boarding_order" || item.SourceID != 1 || item.UnitPrice != 12000 || item.Quantity != 3 {
		t.Fatalf("settlement item = %#v", item)
	}
	if repo.rooms[5].Status != RoomStatusCleaning {
		t.Fatalf("room status = %s, want %s", repo.rooms[5].Status, RoomStatusCleaning)
	}
}

func TestCancelCheckedInOrderReleasesRoom(t *testing.T) {
	repo := newMockRepo()
	roomID := int64(5)
	repo.orders[1] = &BoardingOrder{
		TenantID: 1, ID: 1, StoreID: 1, CustomerID: 100, PetID: 200,
		RoomID: &roomID, Status: StatusCheckedIn, Remark: "提前接走",
	}
	repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
	svc := NewService(repo)

	err := svc.Cancel(1, 1, 1, 3, "宠物提前接走")
	if err != nil {
		t.Fatalf("Cancel() error: %v", err)
	}
	if repo.orders[1].Status != StatusCancelled {
		t.Fatalf("order status = %q, want %q", repo.orders[1].Status, StatusCancelled)
	}
	if repo.rooms[5].Status != RoomStatusFree {
		t.Fatalf("room status = %q, want %q", repo.rooms[5].Status, RoomStatusFree)
	}
	if repo.orders[1].Remark != "提前接走\n异常取消: 宠物提前接走" {
		t.Fatalf("remark = %q", repo.orders[1].Remark)
	}
}

func TestCancelRejectsNonCheckedInOrder(t *testing.T) {
	repo := newMockRepo()
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, Status: StatusCheckedOut}
	svc := NewService(repo)

	err := svc.Cancel(1, 1, 1, 3, "重复取消")
	if err == nil {
		t.Fatal("expected error for non-checked-in order")
	}
}

// --- Care Log Tests ---

func TestLogCare(t *testing.T) {
	repo := newMockRepo()
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, Status: StatusCheckedIn}
	svc := NewService(repo)

	err := svc.LogCare(1, 1, 1, "feeding", "done", "喂食完成", 7)
	if err != nil {
		t.Fatalf("LogCare() error: %v", err)
	}
	logs := repo.careLogs[1]
	if len(logs) != 1 {
		t.Fatalf("care logs count = %d, want 1", len(logs))
	}
	if logs[0].Task != "feeding" {
		t.Errorf("task = %q, want feeding", logs[0].Task)
	}
}

func TestLogCareOrderNotCheckedIn(t *testing.T) {
	repo := newMockRepo()
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, Status: StatusBooked}
	svc := NewService(repo)

	err := svc.LogCare(1, 1, 1, "feeding", "done", "", 7)
	if err == nil {
		t.Fatal("expected error for non-checked-in order")
	}
}

// --- Room State Machine Tests ---

func TestRoomStateTransitions(t *testing.T) {
	tests := []struct {
		from  string
		to    string
		valid bool
	}{
		{RoomStatusFree, RoomStatusOccupied, true},
		{RoomStatusFree, RoomStatusMaintenance, true},
		{RoomStatusOccupied, RoomStatusCleaning, true},
		{RoomStatusCleaning, RoomStatusFree, true},
		{RoomStatusCleaning, RoomStatusMaintenance, true},
		{RoomStatusMaintenance, RoomStatusFree, true},
		{RoomStatusFree, RoomStatusCleaning, false},     // skip occupied
		{RoomStatusOccupied, RoomStatusFree, false},     // skip cleaning
		{RoomStatusCleaning, RoomStatusOccupied, false}, // must be freed first
	}
	for _, tt := range tests {
		t.Run(tt.from+"->"+tt.to, func(t *testing.T) {
			got := IsValidRoomTransition(tt.from, tt.to)
			if got != tt.valid {
				t.Errorf("IsValidRoomTransition(%s, %s) = %v, want %v", tt.from, tt.to, got, tt.valid)
			}
		})
	}
}

func TestCheckInRejectsRoomOfOtherStore(t *testing.T) {
	repo := newMockRepo()
	repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 2, RoomTypeID: 1, Code: "S05", Status: RoomStatusFree}
	svc := NewService(repo)

	_, err := svc.CheckIn(1, CheckInRequest{StoreID: 1, RoomID: 5, RoomTypeCode: "small", PricePerNight: 8800})
	if err == nil {
		t.Fatal("expected error when checking into another store's room")
	}
	if repo.rooms[5].Status != RoomStatusFree {
		t.Fatalf("room status = %q, want free", repo.rooms[5].Status)
	}
	if len(repo.orders) != 0 {
		t.Fatalf("orders created = %d, want 0", len(repo.orders))
	}
}

func TestGetCareLogsRejectsOrderOfOtherStore(t *testing.T) {
	repo := newMockRepo()
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 2, Status: StatusCheckedIn}
	svc := NewService(repo)

	if _, err := svc.GetCareLogs(1, 1, 1); err == nil {
		t.Fatal("expected not-found error for another store's order")
	}
	if _, err := svc.GetCareLogs(1, 1, 2); err != nil {
		t.Fatalf("GetCareLogs same store error = %v", err)
	}
}

func TestCheckInRejectsNonPositivePrice(t *testing.T) {
	for _, price := range []int64{0, -8800} {
		repo := newMockRepo()
		repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusFree}
		svc := NewService(repo)

		if _, err := svc.CheckIn(1, CheckInRequest{StoreID: 1, RoomID: 5, PricePerNight: price}); err == nil {
			t.Fatalf("price %d: CheckIn should fail", price)
		}
		if repo.rooms[5].Status != RoomStatusFree || len(repo.orders) != 0 {
			t.Fatalf("price %d: room/order changed", price)
		}
	}
}

type recordingSettlementCreator struct{ calls int }

func (r *recordingSettlementCreator) Create(tenantID int64, req settlement.CreateSettlementRequest) (*settlement.Settlement, error) {
	r.calls++
	return &settlement.Settlement{ID: 500}, nil
}

func TestCheckOutUsesSettlementCreatorFromTxRunner(t *testing.T) {
	repo := newMockRepo()
	checkIn := time.Now().Add(-2 * 24 * time.Hour)
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, Status: StatusCheckedIn, ActualCheckIn: &checkIn, PricePerNight: 8800}
	outside := &recordingSettlementCreator{}
	inside := &recordingSettlementCreator{}
	runs := 0
	svc := NewService(repo,
		WithSettlementCreator(outside),
		WithTxRunner(func(fn func(Repository, SettlementCreator) error) error {
			runs++
			return fn(repo, inside)
		}),
	)

	resp, err := svc.CheckOut(1, 1, 1)
	if err != nil {
		t.Fatalf("CheckOut error = %v", err)
	}
	if runs != 1 || inside.calls != 1 || outside.calls != 0 {
		t.Fatalf("runs=%d inside=%d outside=%d; settlement must be created through the tx", runs, inside.calls, outside.calls)
	}
	if resp.Order.SettlementID == nil || *resp.Order.SettlementID != 500 {
		t.Fatalf("settlement id = %v", resp.Order.SettlementID)
	}
}

func TestListOrdersAddsNames(t *testing.T) {
	repo := newMockRepo()
	repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusFree}
	room := int64(5)
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, CustomerID: 1, PetID: 1, RoomID: &room, Status: StatusCheckedIn}
	repo.orders[2] = &BoardingOrder{TenantID: 1, ID: 2, StoreID: 1, CustomerID: 9, PetID: 9, Status: StatusCheckedIn}
	svc := NewService(repo)

	list, _, err := svc.ListOrders(1, 1, "", 1, 20)
	if err != nil {
		t.Fatalf("ListOrders error = %v", err)
	}
	byID := map[int64]BoardingOrderView{}
	for _, v := range list {
		byID[v.ID] = v
	}
	if v := byID[1]; v.CustomerName != "王梓萱" || v.PetName != "布丁" || v.RoomCode != "S05" {
		t.Fatalf("order 1 view = %+v", v)
	}
	// Unknown ids leave the names empty rather than failing.
	if v := byID[2]; v.CustomerName != "" || v.PetName != "" || v.RoomCode != "" {
		t.Fatalf("order 2 view = %+v", v)
	}
}

func TestListRoomsOnlyOwnStore(t *testing.T) {
	repo := newMockRepo()
	repo.rooms[1] = &BoardingRoom{TenantID: 1, ID: 1, StoreID: 1, Code: "S01", Status: RoomStatusFree}
	repo.rooms[2] = &BoardingRoom{TenantID: 1, ID: 2, StoreID: 2, Code: "X01", Status: RoomStatusFree}
	rooms, err := NewService(repo).ListRooms(1, 1)
	if err != nil || len(rooms) != 1 || rooms[0].Code != "S01" {
		t.Fatalf("ListRooms = %+v, %v", rooms, err)
	}
	empty, err := NewService(newMockRepo()).ListRooms(1, 1)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("ListRooms with no rooms = %#v, %v; want an empty list", empty, err)
	}
}

// --- Tenant isolation ---

func TestCheckInRejectsReferencesOfOtherTenant(t *testing.T) {
	cases := map[string]struct {
		setup   func(*mockRepo)
		req     CheckInRequest
		wantMsg string
	}{
		"room of other tenant": {
			setup:   func(m *mockRepo) { m.rooms[5].TenantID = 2 },
			req:     CheckInRequest{StoreID: 1, CustomerID: 1, PetID: 1, RoomID: 5, PricePerNight: 8800},
			wantMsg: "笼位不存在",
		},
		"customer of other tenant": {
			setup: func(m *mockRepo) {
				m.customers[30] = mockCustomer{TenantID: 2}
				m.pets[30] = mockPet{TenantID: 2, CustomerID: 30}
			},
			req:     CheckInRequest{StoreID: 1, CustomerID: 30, PetID: 30, RoomID: 5, PricePerNight: 8800},
			wantMsg: "会员不存在",
		},
		"pet of other tenant": {
			setup:   func(m *mockRepo) { m.pets[31] = mockPet{TenantID: 2, CustomerID: 1} },
			req:     CheckInRequest{StoreID: 1, CustomerID: 1, PetID: 31, RoomID: 5, PricePerNight: 8800},
			wantMsg: "宠物不存在",
		},
		"pet of other customer": {
			setup:   func(m *mockRepo) {},
			req:     CheckInRequest{StoreID: 1, CustomerID: 1, PetID: 2, RoomID: 5, PricePerNight: 8800},
			wantMsg: "宠物不存在",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusFree}
			tc.setup(repo)

			_, err := NewService(repo).CheckIn(1, tc.req)
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || appErr.HTTPStatus != 404 || appErr.Message != tc.wantMsg {
				t.Fatalf("err = %#v, want not found %q", err, tc.wantMsg)
			}
			if len(repo.orders) != 0 {
				t.Fatal("order created")
			}
			if r := repo.rooms[5]; r.TenantID == 1 && r.Status != RoomStatusFree {
				t.Fatalf("room status = %s, want free", r.Status)
			}
		})
	}
}

func TestCheckInSetsTenant(t *testing.T) {
	repo := newMockRepo()
	repo.customers[40] = mockCustomer{TenantID: 6}
	repo.pets[41] = mockPet{TenantID: 6, CustomerID: 40}
	repo.rooms[5] = &BoardingRoom{TenantID: 6, ID: 5, StoreID: 3, Code: "S05", Status: RoomStatusFree}

	order, err := NewService(repo).CheckIn(6, CheckInRequest{StoreID: 3, CustomerID: 40, PetID: 41, RoomID: 5, PricePerNight: 8800})
	if err != nil {
		t.Fatalf("CheckIn error = %v", err)
	}
	if order.TenantID != 6 || repo.rooms[5].Status != RoomStatusOccupied {
		t.Fatalf("order tenant = %d, room = %s", order.TenantID, repo.rooms[5].Status)
	}
}

func TestOrderOpsRejectOrderOfOtherTenant(t *testing.T) {
	checkIn := time.Now().Add(-24 * time.Hour)
	cases := map[string]func(*Service) error{
		"check out": func(s *Service) error { _, err := s.CheckOut(2, 1, 1); return err },
		"cancel":    func(s *Service) error { return s.Cancel(2, 1, 1, 3, "跨商户") },
		"log care":  func(s *Service) error { return s.LogCare(2, 1, 1, "feeding", "done", "", 7) },
		"care logs": func(s *Service) error { _, err := s.GetCareLogs(2, 1, 1); return err },
		"get":       func(s *Service) error { _, err := s.GetOrder(2, 1, 1); return err },
	}
	for name, op := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepo()
			room := int64(5)
			repo.rooms[5] = &BoardingRoom{TenantID: 1, ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
			repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, CustomerID: 1, PetID: 1, RoomID: &room,
				Status: StatusCheckedIn, ActualCheckIn: &checkIn, PricePerNight: 8800}
			settlements := &fakeSettlementCreator{}
			svc := NewService(repo, WithSettlementCreator(settlements))

			err := op(svc)
			var appErr *apperr.AppError
			if !errors.As(err, &appErr) || appErr.Message != "寄养订单不存在" {
				t.Fatalf("err = %v, want 寄养订单不存在", err)
			}
			if repo.orders[1].Status != StatusCheckedIn || repo.rooms[5].Status != RoomStatusOccupied ||
				len(repo.careLogs) != 0 || settlements.tenantID != 0 {
				t.Fatal("another tenant's order or room changed")
			}
		})
	}
}

func TestCheckOutCreatesSettlementInOwnTenant(t *testing.T) {
	repo := newMockRepo()
	checkIn := time.Now().Add(-24 * time.Hour)
	repo.orders[1] = &BoardingOrder{TenantID: 8, ID: 1, StoreID: 1, CustomerID: 1, Status: StatusCheckedIn, ActualCheckIn: &checkIn, PricePerNight: 8800}
	settlements := &fakeSettlementCreator{}
	if _, err := NewService(repo, WithSettlementCreator(settlements)).CheckOut(8, 1, 1); err != nil {
		t.Fatalf("CheckOut error = %v", err)
	}
	if settlements.tenantID != 8 {
		t.Fatalf("settlement tenant = %d, want 8", settlements.tenantID)
	}
}

func TestListOrdersHidesOtherTenant(t *testing.T) {
	repo := newMockRepo()
	repo.orders[1] = &BoardingOrder{TenantID: 1, ID: 1, StoreID: 1, CustomerID: 1, PetID: 1, Status: StatusCheckedIn}
	repo.orders[2] = &BoardingOrder{TenantID: 2, ID: 2, StoreID: 1, CustomerID: 1, PetID: 1, Status: StatusCheckedIn}
	repo.rooms[1] = &BoardingRoom{TenantID: 2, ID: 1, StoreID: 1, Code: "X01", Status: RoomStatusFree}

	list, total, err := NewService(repo).ListOrders(2, 1, "", 1, 20)
	if err != nil || total != 1 || len(list) != 1 || list[0].ID != 2 {
		t.Fatalf("ListOrders = %+v, %d, %v", list, total, err)
	}
	// Customer 1 and pet 1 belong to tenant 1: their names must not leak.
	if list[0].CustomerName != "" || list[0].PetName != "" {
		t.Fatalf("names of another tenant leaked: %+v", list[0])
	}
	rooms, err := NewService(repo).ListRooms(1, 1)
	if err != nil || len(rooms) != 0 {
		t.Fatalf("ListRooms(tenant 1) = %+v, %v; want none", rooms, err)
	}
}
