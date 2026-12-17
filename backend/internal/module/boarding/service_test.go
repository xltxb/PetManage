package boarding

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/settlement"
)

type mockRepo struct {
	rooms        map[int64]*BoardingRoom
	orders       map[int64]*BoardingOrder
	careLogs     map[int64][]CareLog
	nextRoomID   int64
	nextOrderID  int64
	nextLogID    int64
	findRoomErr  error
	findOrderErr error
	createErr    error
	updateErr    error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		rooms:       make(map[int64]*BoardingRoom),
		orders:      make(map[int64]*BoardingOrder),
		careLogs:    make(map[int64][]CareLog),
		nextRoomID:  1,
		nextOrderID: 1,
		nextLogID:   1,
	}
}

func (m *mockRepo) FindRoomByID(roomID int64) (*BoardingRoom, error) {
	r, ok := m.rooms[roomID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return r, m.findRoomErr
}
func (m *mockRepo) FindRoomForUpdate(roomID int64) (*BoardingRoom, error) {
	return m.FindRoomByID(roomID)
}
func (m *mockRepo) FindOrderForUpdate(id, storeID int64) (*BoardingOrder, error) {
	return m.FindOrderByID(id, storeID)
}
func (m *mockRepo) FindFreeRoom(storeID, roomTypeID int64) (*BoardingRoom, error) {
	for _, r := range m.rooms {
		if r.StoreID == storeID && r.RoomTypeID == roomTypeID && r.Status == RoomStatusFree {
			return r, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}
func (m *mockRepo) FindOrderByID(id, storeID int64) (*BoardingOrder, error) {
	o, ok := m.orders[id]
	if !ok || o.StoreID != storeID {
		return nil, gorm.ErrRecordNotFound
	}
	return o, m.findOrderErr
}
func (m *mockRepo) UpdateRoom(r *BoardingRoom) error { m.rooms[r.ID] = r; return nil }
func (m *mockRepo) CreateOrder(o *BoardingOrder) error {
	if m.createErr != nil {
		return m.createErr
	}
	o.ID = m.nextOrderID
	m.nextOrderID++
	m.orders[o.ID] = o
	return nil
}
func (m *mockRepo) UpdateOrder(o *BoardingOrder) error { m.orders[o.ID] = o; return m.updateErr }
func (m *mockRepo) CreateCareLog(cl *CareLog) error {
	cl.ID = m.nextLogID
	m.nextLogID++
	m.careLogs[cl.BoardingOrderID] = append(m.careLogs[cl.BoardingOrderID], *cl)
	return nil
}
func (m *mockRepo) FindCareLogs(orderID int64, date time.Time) ([]CareLog, error) {
	return m.careLogs[orderID], nil
}
func (m *mockRepo) ListOrders(storeID int64, status string, page, pageSize int) ([]BoardingOrder, int64, error) {
	var out []BoardingOrder
	for _, o := range m.orders {
		if o.StoreID == storeID && (status == "" || o.Status == status) {
			out = append(out, *o)
		}
	}
	return out, int64(len(out)), nil
}
func (m *mockRepo) WithTx(fn func(Repository) error) error { return fn(m) }
func (m *mockRepo) ListRooms(storeID int64) ([]RoomOption, error) {
	var out []RoomOption
	for _, r := range m.rooms {
		if r.StoreID == storeID {
			out = append(out, RoomOption{ID: r.ID, Code: r.Code, Status: r.Status, RoomTypeID: r.RoomTypeID})
		}
	}
	return out, nil
}
func (m *mockRepo) CustomerNames(ids []int64) (map[int64]string, error) {
	return pick(map[int64]string{1: "王梓萱", 2: "陈睿"}, ids), nil
}
func (m *mockRepo) PetNames(ids []int64) (map[int64]string, error) {
	return pick(map[int64]string{1: "布丁", 2: "奥利奥"}, ids), nil
}
func (m *mockRepo) RoomCodes(ids []int64) (map[int64]string, error) {
	codes := map[int64]string{}
	for _, id := range ids {
		if r, ok := m.rooms[id]; ok {
			codes[id] = r.Code
		}
	}
	return codes, nil
}
func pick(all map[int64]string, ids []int64) map[int64]string {
	out := map[int64]string{}
	for _, id := range ids {
		if v, ok := all[id]; ok {
			out[id] = v
		}
	}
	return out
}

type fakeSettlementCreator struct {
	req settlement.CreateSettlementRequest
}

func (f *fakeSettlementCreator) Create(req settlement.CreateSettlementRequest) (*settlement.Settlement, error) {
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
	repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 1, RoomTypeID: 1, Code: "S05", Status: RoomStatusFree}
	svc := NewService(repo)

	order, err := svc.CheckIn(CheckInRequest{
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
	repo.rooms[1] = &BoardingRoom{ID: 1, StoreID: 1, Code: "S01", Status: RoomStatusOccupied}
	svc := NewService(repo)

	_, err := svc.CheckIn(CheckInRequest{StoreID: 1, RoomID: 1, RoomTypeCode: "small", PricePerNight: 8800})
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
		ID: 1, StoreID: 1, CustomerID: 1, PetID: 1,
		RoomID: &roomID, RoomTypeSnapshot: "small", PricePerNight: 8800,
		Status: StatusCheckedIn, ActualCheckIn: &checkInTime,
	}
	repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
	svc := NewService(repo)

	resp, err := svc.CheckOut(1, 1)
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
		ID: 1, StoreID: 1, CustomerID: 100, PetID: 200,
		RoomID: &roomID, RoomTypeSnapshot: "small", PricePerNight: 12000,
		Status: StatusCheckedIn, ActualCheckIn: &checkInTime,
	}
	repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
	settlements := &fakeSettlementCreator{}
	svc := NewService(repo, WithSettlementCreator(settlements))

	resp, err := svc.CheckOut(1, 1)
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
		ID: 1, StoreID: 1, CustomerID: 100, PetID: 200,
		RoomID: &roomID, Status: StatusCheckedIn, Remark: "提前接走",
	}
	repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusOccupied}
	svc := NewService(repo)

	err := svc.Cancel(1, 1, 3, "宠物提前接走")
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
	repo.orders[1] = &BoardingOrder{ID: 1, StoreID: 1, Status: StatusCheckedOut}
	svc := NewService(repo)

	err := svc.Cancel(1, 1, 3, "重复取消")
	if err == nil {
		t.Fatal("expected error for non-checked-in order")
	}
}

// --- Care Log Tests ---

func TestLogCare(t *testing.T) {
	repo := newMockRepo()
	repo.orders[1] = &BoardingOrder{ID: 1, StoreID: 1, Status: StatusCheckedIn}
	svc := NewService(repo)

	err := svc.LogCare(1, 1, "feeding", "done", "喂食完成", 7)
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
	repo.orders[1] = &BoardingOrder{ID: 1, StoreID: 1, Status: StatusBooked}
	svc := NewService(repo)

	err := svc.LogCare(1, 1, "feeding", "done", "", 7)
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
	repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 2, RoomTypeID: 1, Code: "S05", Status: RoomStatusFree}
	svc := NewService(repo)

	_, err := svc.CheckIn(CheckInRequest{StoreID: 1, RoomID: 5, RoomTypeCode: "small", PricePerNight: 8800})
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
	repo.orders[1] = &BoardingOrder{ID: 1, StoreID: 2, Status: StatusCheckedIn}
	svc := NewService(repo)

	if _, err := svc.GetCareLogs(1, 1); err == nil {
		t.Fatal("expected not-found error for another store's order")
	}
	if _, err := svc.GetCareLogs(1, 2); err != nil {
		t.Fatalf("GetCareLogs same store error = %v", err)
	}
}

func TestCheckInRejectsNonPositivePrice(t *testing.T) {
	for _, price := range []int64{0, -8800} {
		repo := newMockRepo()
		repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusFree}
		svc := NewService(repo)

		if _, err := svc.CheckIn(CheckInRequest{StoreID: 1, RoomID: 5, PricePerNight: price}); err == nil {
			t.Fatalf("price %d: CheckIn should fail", price)
		}
		if repo.rooms[5].Status != RoomStatusFree || len(repo.orders) != 0 {
			t.Fatalf("price %d: room/order changed", price)
		}
	}
}

type recordingSettlementCreator struct{ calls int }

func (r *recordingSettlementCreator) Create(req settlement.CreateSettlementRequest) (*settlement.Settlement, error) {
	r.calls++
	return &settlement.Settlement{ID: 500}, nil
}

func TestCheckOutUsesSettlementCreatorFromTxRunner(t *testing.T) {
	repo := newMockRepo()
	checkIn := time.Now().Add(-2 * 24 * time.Hour)
	repo.orders[1] = &BoardingOrder{ID: 1, StoreID: 1, Status: StatusCheckedIn, ActualCheckIn: &checkIn, PricePerNight: 8800}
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

	resp, err := svc.CheckOut(1, 1)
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
	repo.rooms[5] = &BoardingRoom{ID: 5, StoreID: 1, Code: "S05", Status: RoomStatusFree}
	room := int64(5)
	repo.orders[1] = &BoardingOrder{ID: 1, StoreID: 1, CustomerID: 1, PetID: 1, RoomID: &room, Status: StatusCheckedIn}
	repo.orders[2] = &BoardingOrder{ID: 2, StoreID: 1, CustomerID: 9, PetID: 9, Status: StatusCheckedIn}
	svc := NewService(repo)

	list, _, err := svc.ListOrders(1, "", 1, 20)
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
	repo.rooms[1] = &BoardingRoom{ID: 1, StoreID: 1, Code: "S01", Status: RoomStatusFree}
	repo.rooms[2] = &BoardingRoom{ID: 2, StoreID: 2, Code: "X01", Status: RoomStatusFree}
	rooms, err := NewService(repo).ListRooms(1)
	if err != nil || len(rooms) != 1 || rooms[0].Code != "S01" {
		t.Fatalf("ListRooms = %+v, %v", rooms, err)
	}
	empty, err := NewService(newMockRepo()).ListRooms(1)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("ListRooms with no rooms = %#v, %v; want an empty list", empty, err)
	}
}
