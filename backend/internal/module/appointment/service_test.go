package appointment

import (
	"fmt"
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/notification"
)

// mockRepo implements Repository for testing
type mockRepo struct {
	appointments   map[int64]*Appointment
	nextID         int64
	conflictExists bool
	checkedEnd     time.Time
	offerings      map[int64]ServiceOffering
	petOwners      map[int64]int64
	createdItems   []AppointmentItem
	findErr        error
	createErr      error
	updateErr      error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		appointments: make(map[int64]*Appointment),
		nextID:       1,
		offerings:    map[int64]ServiceOffering{1: {ID: 1, Name: "全套SPA·小型犬", Price: 26800, DurationMin: 90}},
		petOwners:    map[int64]int64{1: 1, 200: 100},
	}
}

func (m *mockRepo) FindByID(id int64) (*Appointment, error) {
	a, ok := m.appointments[id]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	return a, m.findErr
}

func (m *mockRepo) FindByIDWithStore(id, storeID int64) (*Appointment, error) {
	a, ok := m.appointments[id]
	if !ok || a.StoreID != storeID {
		return nil, gorm.ErrRecordNotFound
	}
	return a, m.findErr
}

func (m *mockRepo) CheckResourceConflict(storeID, stationID int64, start, end time.Time, excludeID int64) (bool, error) {
	m.checkedEnd = end
	return m.conflictExists, nil
}

func (m *mockRepo) ListStationBookings(storeID, stationID int64, start, end time.Time) ([]Appointment, error) {
	var list []Appointment
	for _, a := range m.appointments {
		if a.StoreID != storeID || a.StationID == nil || *a.StationID != stationID {
			continue
		}
		if a.Status == StatusCancelled || a.Status == StatusNoShow || a.Status == StatusCompleted {
			continue
		}
		if a.ScheduledStart.Before(end) && a.ScheduledEnd.After(start) {
			list = append(list, *a)
		}
	}
	return list, nil
}

func (m *mockRepo) ListServiceOfferings(storeID int64) ([]ServiceOffering, error) {
	var list []ServiceOffering
	for _, o := range m.offerings {
		list = append(list, o)
	}
	return list, nil
}
func (m *mockRepo) FindServiceOffering(id, storeID int64) (*ServiceOffering, error) {
	o, ok := m.offerings[id]
	if !ok || storeID != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return &o, nil
}
func (m *mockRepo) ListStations(storeID int64) ([]Station, error) {
	return []Station{{ID: 1, Name: "美容A位", Type: "beauty"}}, nil
}
func (m *mockRepo) FindPetOwnerID(petID int64) (int64, error) {
	owner, ok := m.petOwners[petID]
	if !ok {
		return 0, gorm.ErrRecordNotFound
	}
	return owner, nil
}
func (m *mockRepo) FindItemsFor(ids []int64) ([]AppointmentItem, error) {
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	var out []AppointmentItem
	for _, it := range m.createdItems {
		if want[it.AppointmentID] {
			out = append(out, it)
		}
	}
	return out, nil
}
func (m *mockRepo) PetNames(ids []int64) (map[int64]string, error) {
	return pickNames(map[int64]string{1: "布丁"}, ids), nil
}
func (m *mockRepo) CustomerNames(ids []int64) (map[int64]string, error) {
	return pickNames(map[int64]string{1: "王梓萱"}, ids), nil
}
func pickNames(all map[int64]string, ids []int64) map[int64]string {
	out := map[int64]string{}
	for _, id := range ids {
		if name, ok := all[id]; ok {
			out[id] = name
		}
	}
	return out
}
func (m *mockRepo) LockStation(storeID, stationID int64) error { return nil }
func (m *mockRepo) WithTx(fn func(Repository) error) error     { return fn(m) }

func (m *mockRepo) Create(a *Appointment) error {
	if m.createErr != nil {
		return m.createErr
	}
	a.ID = m.nextID
	m.nextID++
	m.appointments[a.ID] = a
	return nil
}

func (m *mockRepo) Update(a *Appointment) error {
	if m.updateErr != nil {
		return m.updateErr
	}
	m.appointments[a.ID] = a
	return nil
}

func (m *mockRepo) CreateItems(items []AppointmentItem) error {
	m.createdItems = append(m.createdItems, items...)
	return nil
}
func (m *mockRepo) FindItems(appointmentID int64) ([]AppointmentItem, error) { return nil, nil }
func (m *mockRepo) ListByStore(storeID int64, status string, start, end time.Time, page, pageSize int) ([]Appointment, int64, error) {
	var list []Appointment
	for _, a := range m.appointments {
		if a.StoreID != storeID {
			continue
		}
		if status != "" && a.Status != status {
			continue
		}
		if !start.IsZero() && a.ScheduledStart.Before(start) {
			continue
		}
		if !end.IsZero() && !a.ScheduledStart.Before(end) {
			continue
		}
		list = append(list, *a)
	}
	return list, int64(len(list)), nil
}

type fakeNotifier struct {
	sent []notification.SendRequest
}

func (f *fakeNotifier) Send(req notification.SendRequest) error {
	f.sent = append(f.sent, req)
	return nil
}

type fakeSettingsProvider struct {
	settings map[string]interface{}
	err      error
}

func (f fakeSettingsProvider) GetAll(storeID int64) (map[string]interface{}, error) {
	return f.settings, f.err
}

// --- State Machine Tests ---

func TestStateMachineValidTransitions(t *testing.T) {
	tests := []struct {
		from   string
		action string
		valid  bool
	}{
		{"pending", "arrive", true},
		{"pending", "cancel", true},
		{"pending", "no_show", true},
		{"arrived", "start", true},
		{"arrived", "cancel", true},
		{"in_progress", "complete", true},
		// Invalid transitions
		{"pending", "complete", false},
		{"completed", "cancel", false},
		{"cancelled", "arrive", false},
		{"no_show", "arrive", false},
		{"in_progress", "cancel", false},
	}

	for _, tt := range tests {
		t.Run(tt.from+"->"+tt.action, func(t *testing.T) {
			got := IsValidTransition(tt.from, tt.action)
			if got != tt.valid {
				t.Errorf("IsValidTransition(%s, %s) = %v, want %v", tt.from, tt.action, got, tt.valid)
			}
		})
	}
}

func TestTransitionArrive(t *testing.T) {
	repo := newMockRepo()
	now := time.Now()
	repo.appointments[1] = &Appointment{
		ID: 1, StoreID: 1, Status: "pending",
		ScheduledStart: now.Add(time.Hour),
	}
	svc := NewService(repo)

	err := svc.Transition(1, 1, "arrive")
	if err != nil {
		t.Fatalf("Transition arrive error: %v", err)
	}
	if repo.appointments[1].Status != "arrived" {
		t.Errorf("Status = %q, want arrived", repo.appointments[1].Status)
	}
}

func TestTransitionInvalid(t *testing.T) {
	repo := newMockRepo()
	repo.appointments[1] = &Appointment{ID: 1, StoreID: 1, Status: "pending"}
	svc := NewService(repo)

	err := svc.Transition(1, 1, "complete")
	if err == nil {
		t.Fatal("expected error for invalid transition")
	}
}

func TestTransitionCompleteFlow(t *testing.T) {
	repo := newMockRepo()
	repo.appointments[1] = &Appointment{ID: 1, StoreID: 1, Status: "pending"}
	svc := NewService(repo)

	steps := []string{"arrive", "start", "complete"}
	for _, step := range steps {
		if err := svc.Transition(1, 1, step); err != nil {
			t.Fatalf("Transition %s error: %v", step, err)
		}
	}
	if repo.appointments[1].Status != "completed" {
		t.Errorf("final Status = %q, want completed", repo.appointments[1].Status)
	}
}

// --- Creation Tests ---

func TestCreateAppointment(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)

	start := time.Now().Add(2 * time.Hour)
	end := start.Add(90 * time.Minute)

	req := CreateAppointmentRequest{
		StoreID:        1,
		CustomerID:     1,
		PetID:          1,
		ScheduledStart: start,
		ScheduledEnd:   end,
		StationID:      1,
		StaffUserID:    4,
		TotalAmount:    26800,
		Items: []CreateAppointmentItem{
			{ServiceOfferingID: 1, ServiceName: "全套SPA·小型犬", Price: 26800, DurationMin: 90, StationID: 1},
		},
		CreatedBy: 3,
	}

	a, err := svc.Create(req)
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if a.Status != "pending" {
		t.Errorf("Status = %q, want pending", a.Status)
	}
	if a.TotalAmount != 26800 {
		t.Errorf("TotalAmount = %d, want 26800", a.TotalAmount)
	}
}

func TestCreateAppointmentSendsConfirmationNotification(t *testing.T) {
	repo := newMockRepo()
	notifier := &fakeNotifier{}
	svc := NewService(repo, WithNotifier(notifier))
	start := time.Date(2026, 6, 3, 10, 0, 0, 0, time.UTC)

	appt, err := svc.Create(CreateAppointmentRequest{
		StoreID:        1,
		CustomerID:     100,
		PetID:          200,
		StationID:      10,
		ScheduledStart: start,
		Items: []CreateAppointmentItem{
			{ServiceOfferingID: 1, ServiceName: "全套SPA", Price: 26800, DurationMin: 90},
		},
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if appt.ScheduledEnd.Sub(start) != 90*time.Minute {
		t.Fatalf("scheduled end = %s, want 90m after start", appt.ScheduledEnd)
	}
	if len(notifier.sent) != 1 || notifier.sent[0].TemplateCode != "appointment_confirmed" {
		t.Fatalf("sent notifications = %#v", notifier.sent)
	}
}

func TestGetWeekScheduleGroupsStationAppointments(t *testing.T) {
	repo := newMockRepo()
	weekStart := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	stationSeven := int64(7)
	stationEight := int64(8)
	repo.appointments[1] = &Appointment{
		ID: 1, StoreID: 1, Status: StatusPending, StationID: &stationSeven,
		ScheduledStart: weekStart.Add(10 * time.Hour), ScheduledEnd: weekStart.Add(11 * time.Hour),
	}
	repo.appointments[2] = &Appointment{
		ID: 2, StoreID: 1, Status: StatusArrived, StationID: &stationSeven,
		ScheduledStart: weekStart.AddDate(0, 0, 2).Add(14 * time.Hour), ScheduledEnd: weekStart.AddDate(0, 0, 2).Add(15 * time.Hour),
	}
	repo.appointments[3] = &Appointment{
		ID: 3, StoreID: 1, Status: StatusPending, StationID: &stationEight,
		ScheduledStart: weekStart.Add(12 * time.Hour), ScheduledEnd: weekStart.Add(13 * time.Hour),
	}

	svc := NewService(repo)
	schedule, err := svc.GetWeekSchedule(1, stationSeven, weekStart)
	if err != nil {
		t.Fatalf("GetWeekSchedule error = %v", err)
	}
	if schedule.StationID != stationSeven {
		t.Fatalf("station id = %d, want %d", schedule.StationID, stationSeven)
	}
	if len(schedule.Days) != 7 {
		t.Fatalf("days = %d, want 7", len(schedule.Days))
	}
	if got := len(schedule.Days[0].Appointments); got != 1 {
		t.Fatalf("day 0 appointments = %d, want 1", got)
	}
	if schedule.Days[0].Appointments[0].ID != 1 {
		t.Fatalf("day 0 appointment id = %d, want 1", schedule.Days[0].Appointments[0].ID)
	}
	if got := len(schedule.Days[2].Appointments); got != 1 {
		t.Fatalf("day 2 appointments = %d, want 1", got)
	}
	if schedule.Days[2].Appointments[0].ID != 2 {
		t.Fatalf("day 2 appointment id = %d, want 2", schedule.Days[2].Appointments[0].ID)
	}
}

func TestCreateAppointmentResourceConflict(t *testing.T) {
	repo := newMockRepo()
	repo.conflictExists = true
	svc := NewService(repo)

	start := time.Now().Add(2 * time.Hour)
	req := CreateAppointmentRequest{
		StoreID:        1,
		StationID:      1,
		ScheduledStart: start,
		ScheduledEnd:   start.Add(time.Hour),
		Items:          []CreateAppointmentItem{},
	}

	_, err := svc.Create(req)
	if err == nil {
		t.Fatal("expected resource conflict error")
	}
	if ae, ok := err.(interface{ CodeVal() int }); ok {
		_ = ae
	}
}

func TestCalculateTotalAmount(t *testing.T) {
	svc := NewService(newMockRepo())
	items := []CreateAppointmentItem{
		{Price: 26800, DurationMin: 90},
		{Price: 8800, DurationMin: 45},
	}
	amount, duration := svc.CalculateTotals(items)
	if amount != 35600 {
		t.Errorf("amount = %d, want 35600", amount)
	}
	if duration != 135 {
		t.Errorf("duration = %d, want 135", duration)
	}
}

func TestGetAvailableSlotsUsesConfiguredBusinessHours(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{
			"store.business_hours": map[string]interface{}{"open": "10:00", "close": "12:00"},
		},
	}))

	slots, err := svc.GetAvailableSlots(1, 1, time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetAvailableSlots error = %v", err)
	}

	want := []string{"10:00-10:30", "10:30-11:00", "11:00-11:30", "11:30-12:00"}
	if len(slots) != len(want) {
		t.Fatalf("slots = %#v, want %#v", slots, want)
	}
	for i := range want {
		if slots[i] != want[i] {
			t.Fatalf("slots = %#v, want %#v", slots, want)
		}
	}
}

func TestCreateChecksConflictWithEndComputedFromItems(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	start := time.Date(2026, 6, 3, 2, 30, 0, 0, time.UTC)

	_, err := svc.Create(CreateAppointmentRequest{
		StoreID: 1, StationID: 3, ScheduledStart: start,
		Items: []CreateAppointmentItem{{ServiceName: "洗护", Price: 8800, DurationMin: 60}},
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if want := start.Add(time.Hour); !repo.checkedEnd.Equal(want) {
		t.Fatalf("conflict checked with end %v, want %v", repo.checkedEnd, want)
	}
}

func TestCreateRejectsInvalidTimeRange(t *testing.T) {
	start := time.Date(2026, 6, 3, 2, 30, 0, 0, time.UTC)
	cases := map[string]CreateAppointmentRequest{
		"no end, no duration": {StoreID: 1, ScheduledStart: start},
		"end before start":    {StoreID: 1, ScheduledStart: start, ScheduledEnd: start.Add(-time.Hour)},
		"no start":            {StoreID: 1, Items: []CreateAppointmentItem{{DurationMin: 30}}},
	}
	for name, req := range cases {
		repo := newMockRepo()
		if _, err := NewService(repo).Create(req); err == nil {
			t.Fatalf("%s: Create should fail", name)
		}
		if len(repo.appointments) != 0 {
			t.Fatalf("%s: appointment created", name)
		}
	}
}

func TestGetAvailableSlotsIgnoresReleasedBookings(t *testing.T) {
	repo := newMockRepo()
	loc, _ := time.LoadLocation("Asia/Shanghai")
	station := int64(1)
	at := func(h, m int) time.Time { return time.Date(2026, 6, 3, h, m, 0, 0, loc) }
	for i, st := range []string{StatusCancelled, StatusNoShow} {
		repo.appointments[int64(i+1)] = &Appointment{ID: int64(i + 1), StoreID: 1, StationID: &station, Status: st,
			ScheduledStart: at(10, 0), ScheduledEnd: at(10, 30)}
	}
	repo.appointments[3] = &Appointment{ID: 3, StoreID: 1, StationID: &station, Status: StatusPending,
		ScheduledStart: at(11, 0), ScheduledEnd: at(11, 30)}
	svc := NewService(repo, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{
			"store.business_hours": map[string]interface{}{"open": "10:00", "close": "12:00"},
		},
	}))

	slots, err := svc.GetAvailableSlots(1, station, time.Date(2026, 6, 3, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("GetAvailableSlots error = %v", err)
	}
	want := []string{"10:00-10:30", "10:30-11:00", "11:30-12:00"}
	if fmt.Sprint(slots) != fmt.Sprint(want) {
		t.Fatalf("slots = %v, want %v (cancelled/no-show free, pending blocks)", slots, want)
	}
}

func TestCreateUsesStoreOfferingPriceNotClientPrice(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)

	a, err := svc.Create(CreateAppointmentRequest{
		StoreID: 1, StationID: 1, ScheduledStart: start, TotalAmount: 1,
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1, ServiceName: "改过的名字", Price: 1, DurationMin: 5}},
	})
	if err != nil {
		t.Fatalf("Create error = %v", err)
	}
	if a.TotalAmount != 26800 {
		t.Fatalf("TotalAmount = %d, want the offering price 26800", a.TotalAmount)
	}
	if want := start.Add(90 * time.Minute); !a.ScheduledEnd.Equal(want) {
		t.Fatalf("ScheduledEnd = %v, want %v (offering duration)", a.ScheduledEnd, want)
	}
	if len(repo.createdItems) != 1 || repo.createdItems[0].ServiceName != "全套SPA·小型犬" || repo.createdItems[0].Price != 26800 {
		t.Fatalf("items = %#v", repo.createdItems)
	}
}

func TestCreateRejectsUnknownOrOtherStoreOffering(t *testing.T) {
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		store   int64
		offerID int64
	}{{"unknown offering", 1, 404}, {"other store", 2, 1}} {
		repo := newMockRepo()
		_, err := NewService(repo).Create(CreateAppointmentRequest{
			StoreID: tc.store, ScheduledStart: start,
			Items: []CreateAppointmentItem{{ServiceOfferingID: tc.offerID, DurationMin: 30}},
		})
		if err == nil {
			t.Fatalf("%s: Create should fail", tc.name)
		}
		if len(repo.appointments) != 0 {
			t.Fatalf("%s: appointment created", tc.name)
		}
	}
}

func TestCreateRejectsPetOfAnotherCustomer(t *testing.T) {
	repo := newMockRepo()
	repo.petOwners[7] = 2
	_, err := NewService(repo).Create(CreateAppointmentRequest{
		StoreID: 1, CustomerID: 1, PetID: 7, ScheduledStart: time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC),
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
	})
	if err == nil {
		t.Fatal("Create should reject a pet that belongs to another customer")
	}
	if len(repo.appointments) != 0 {
		t.Fatal("appointment created")
	}
}

func TestListAddsPetCustomerAndItems(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)
	start := time.Date(2026, 6, 3, 2, 0, 0, 0, time.UTC)
	member, err := svc.Create(CreateAppointmentRequest{
		StoreID: 1, CustomerID: 1, PetID: 1, ScheduledStart: start,
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
	})
	if err != nil {
		t.Fatalf("Create member booking: %v", err)
	}
	walkIn, err := svc.Create(CreateAppointmentRequest{
		StoreID: 1, ContactName: "李女士", ScheduledStart: start.Add(3 * time.Hour),
		Items: []CreateAppointmentItem{{ServiceOfferingID: 1}},
	})
	if err != nil {
		t.Fatalf("Create walk-in booking: %v", err)
	}

	list, total, err := svc.List(1, "", time.Time{}, time.Time{}, 1, 20)
	if err != nil || total != 2 || len(list) != 2 {
		t.Fatalf("List = %d items, total %d, err %v", len(list), total, err)
	}
	byID := map[int64]AppointmentView{}
	for _, v := range list {
		byID[v.ID] = v
	}
	m := byID[member.ID]
	if m.Pet == nil || m.Pet.Name != "布丁" || m.Customer == nil || m.Customer.Name != "王梓萱" {
		t.Fatalf("member booking pet/customer = %+v / %+v", m.Pet, m.Customer)
	}
	if len(m.Items) != 1 || m.Items[0].ServiceName != "全套SPA·小型犬" {
		t.Fatalf("member booking items = %+v", m.Items)
	}
	w := byID[walkIn.ID]
	if w.Pet != nil || w.Customer != nil || w.ContactName != "李女士" || len(w.Items) != 1 {
		t.Fatalf("walk-in view = %+v", w)
	}
}
