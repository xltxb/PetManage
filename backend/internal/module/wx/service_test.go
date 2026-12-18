package wx

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/appointment"
	"pawprint/backend/internal/module/member"
)

// fakeRepo: store 1 belongs to tenant 1, store 2 to tenant 2. Pets and the
// offering are in tenant 1.
type fakeRepo struct {
	customer     *member.Customer
	customers    []*member.Customer
	offering     *ServiceOffering
	petOwners    map[int64]int64
	storeTenants map[int64]int64
	stations     int64
	busy         [][2]time.Time
	listedFrom   time.Time
	tiers        []member.MembershipTier
	ledgerCall   []interface{}
	ordersCall   []interface{}
	retired      map[int64]bool
	merged       [][2]int64
	phoneTaken   bool
	strict       bool
	grants       map[string]int
	messages     []messageRow
	messageCall  []interface{}
}

func (f *fakeRepo) FindCustomer(tenantID, customerID int64) (*member.Customer, error) {
	for _, c := range f.customers {
		if c.TenantID == tenantID && c.ID == customerID && !f.retired[c.ID] {
			return c, nil
		}
	}
	// Unless strict, a customer the test did not set up exists (tokens in
	// most tests name such customers).
	if !f.strict && !f.retired[customerID] {
		return &member.Customer{ID: customerID, TenantID: tenantID}, nil
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeRepo) FindCustomerByPhone(tenantID int64, phone string) (*member.Customer, error) {
	for _, c := range f.customers {
		if c.TenantID == tenantID && c.Phone == phone && !f.retired[c.ID] {
			return c, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeRepo) SetPhone(tenantID, customerID int64, phone string) error {
	if f.phoneTaken {
		return ErrPhoneTaken
	}
	c, err := f.FindCustomer(tenantID, customerID)
	if err != nil {
		return err
	}
	c.Phone = phone
	return nil
}

func (f *fakeRepo) MergeCustomer(tenantID, fromID, intoID int64) error {
	f.merged = append(f.merged, [2]int64{fromID, intoID})
	from, _ := f.FindCustomer(tenantID, fromID)
	into, _ := f.FindCustomer(tenantID, intoID)
	into.WechatOpenID = from.WechatOpenID
	if f.retired == nil {
		f.retired = map[int64]bool{}
	}
	f.retired[fromID] = true
	return nil
}

func (f *fakeRepo) ListMessages(tenantID, customerID int64, codes []string, limit, offset int) ([]messageRow, error) {
	f.messageCall = []interface{}{tenantID, customerID, strings.Join(codes, ","), limit, offset}
	return f.messages, nil
}

func (f *fakeRepo) CountUnreadMessages(tenantID, customerID int64, codes []string) (int64, error) {
	var n int64
	for _, m := range f.messages {
		if m.ReadAt == nil {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) MarkMessagesRead(tenantID, customerID int64, codes []string) error {
	now := time.Now()
	for i := range f.messages {
		f.messages[i].ReadAt = &now
	}
	return nil
}

func (f *fakeRepo) ListTiers(tenantID int64) ([]member.MembershipTier, error) {
	var out []member.MembershipTier
	for _, t := range f.tiers {
		if t.TenantID == tenantID {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeRepo) ListLedger(tenantID, customerID int64, kind string, limit, offset int) ([]LedgerEntry, error) {
	f.ledgerCall = []interface{}{tenantID, customerID, kind, limit, offset}
	return nil, nil
}

func (f *fakeRepo) ListOrders(tenantID, customerID int64, limit, offset int) ([]Order, error) {
	f.ordersCall = []interface{}{tenantID, customerID, limit, offset}
	return nil, nil
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		offering:     &ServiceOffering{ID: 8, Name: "全套SPA", Price: 26800, DurationMin: 90},
		petOwners:    map[int64]int64{2: 1},
		storeTenants: map[int64]int64{1: 1, 2: 2},
	}
}

// me is customer 1 of tenant 1.
var me = CustomerIdentity{TenantID: 1, CustomerID: 1}

func (f *fakeRepo) FindTenantIDByCode(code string) (int64, error) {
	if code == "default" {
		return 1, nil
	}
	return 0, gorm.ErrRecordNotFound
}

func (f *fakeRepo) ListStores(tenantID int64) ([]Store, error) {
	var out []Store
	for id, t := range f.storeTenants {
		if t == tenantID {
			out = append(out, Store{ID: id, Name: fmt.Sprintf("店%d", id)})
		}
	}
	return out, nil
}

func (f *fakeRepo) ListPets(tenantID, customerID int64) ([]Pet, error) {
	var out []Pet
	for id, owner := range f.petOwners {
		if tenantID == 1 && owner == customerID {
			out = append(out, Pet{ID: id, Name: fmt.Sprintf("宠物%d", id)})
		}
	}
	return out, nil
}

func (f *fakeRepo) CreatePet(tenantID, customerID int64, req CreatePetRequest) (int64, error) {
	id := int64(100 + len(f.petOwners))
	f.petOwners[id] = customerID
	return id, nil
}

func (f *fakeRepo) ListCustomerAppointments(tenantID, customerID int64, from time.Time) ([]MyAppointment, error) {
	f.listedFrom = from
	return []MyAppointment{{ID: 99}}, nil
}

func (f *fakeRepo) CountStations(tenantID, storeID int64) (int64, error) { return f.stations, nil }

func (f *fakeRepo) CountBusy(tenantID, storeID int64, start, end time.Time) (int64, error) {
	var n int64
	for _, b := range f.busy {
		if b[0].Before(end) && b[1].After(start) {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) FindStoreTenant(storeID int64) (int64, error) {
	t, ok := f.storeTenants[storeID]
	if !ok {
		return 0, gorm.ErrRecordNotFound
	}
	return t, nil
}

func (f *fakeRepo) FindPetOwnerID(tenantID, petID int64) (int64, error) {
	owner, ok := f.petOwners[petID]
	if !ok || tenantID != 1 {
		return 0, gorm.ErrRecordNotFound
	}
	return owner, nil
}

const testSecret = "test-wx-secret"

func int64Ptr(v int64) *int64 { return &v }

func (f *fakeRepo) FindCustomerByOpenID(tenantID int64, openID string) (*member.Customer, error) {
	for _, c := range f.customers {
		if c.TenantID == tenantID && c.WechatOpenID == openID {
			return c, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeRepo) FindEntryTier(tenantID int64) (int64, error) {
	if _, ok := map[int64]bool{1: true, 2: true}[tenantID]; !ok {
		return 0, gorm.ErrRecordNotFound
	}
	return tenantID * 10, nil // tier 10 in tenant 1, tier 20 in tenant 2
}

func (f *fakeRepo) AddSubscriptions(tenantID, customerID int64, codes []string) error {
	if f.grants == nil {
		f.grants = map[string]int{}
	}
	for _, c := range codes {
		f.grants[fmt.Sprintf("%d/%d/%s", tenantID, customerID, c)]++
	}
	return nil
}

func (f *fakeRepo) SetUnionID(tenantID, customerID int64, unionID string) error {
	c, err := f.FindCustomer(tenantID, customerID)
	if err != nil {
		return err
	}
	c.WechatUnionID = unionID
	return nil
}

func (f *fakeRepo) CreateCustomer(c *member.Customer) error {
	c.ID = int64(len(f.customers) + 1)
	f.customer = c
	f.customers = append(f.customers, c)
	return nil
}

func (f *fakeRepo) ListBookableOfferings(tenantID, storeID int64) ([]ServiceOffering, error) {
	if tenantID != 1 {
		return nil, nil
	}
	return []ServiceOffering{*f.offering}, nil
}

func (f *fakeRepo) FindOffering(tenantID, id, storeID int64) (*ServiceOffering, error) {
	if f.offering == nil || f.offering.ID != id || tenantID != 1 {
		return nil, gorm.ErrRecordNotFound
	}
	return f.offering, nil
}

type fakeAppointmentCreator struct {
	tenantID int64
	req      appointment.CreateAppointmentRequest
}

func (f *fakeAppointmentCreator) Create(tenantID int64, req appointment.CreateAppointmentRequest) (*appointment.Appointment, error) {
	f.tenantID = tenantID
	f.req = req
	return &appointment.Appointment{ID: 99, StoreID: req.StoreID, CustomerID: &req.CustomerID, Source: req.Source}, nil
}

type fakeSettingsProvider struct {
	settings map[string]interface{}
	err      error
}

func (f fakeSettingsProvider) GetAll(tenantID, storeID int64) (map[string]interface{}, error) {
	return f.settings, f.err
}

func TestMockLoginCreatesCustomerForCode(t *testing.T) {
	repo := newFakeRepo()
	svc := newDevService(repo, nil, WithTokenSecret(testSecret))

	resp, err := svc.Login("", LoginRequest{Code: "mock-openid-001", StoreID: 1})
	if err != nil {
		t.Fatalf("Login error = %v", err)
	}
	if resp.CustomerID == 0 || resp.Token == "" {
		t.Fatalf("response = %#v", resp)
	}
	if repo.customer.Source != 2 {
		t.Fatalf("customer source = %d, want 2", repo.customer.Source)
	}
	if repo.customer.TierID != 10 || repo.customer.TenantID != 1 {
		t.Fatalf("new customer tier %d tenant %d, want the tenant's entry tier 10 in tenant 1", repo.customer.TierID, repo.customer.TenantID)
	}
}

func TestCreateAppointmentUsesAppointmentRules(t *testing.T) {
	repo := newFakeRepo()
	appt := &fakeAppointmentCreator{}
	svc := newDevService(repo, appt)
	start := time.Date(2031, 6, 3, 2, 0, 0, 0, time.UTC)

	_, err := svc.CreateAppointment("", me, CreateAppointmentRequest{
		StoreID: 1, PetID: 2, ScheduledStart: start, ServiceOfferingID: 8,
	})
	if err != nil {
		t.Fatalf("CreateAppointment error = %v", err)
	}
	if appt.req.Source != 2 || len(appt.req.Items) != 1 {
		t.Fatalf("appointment request = %#v", appt.req)
	}
}

func TestCreateAppointmentRejectsWhenOnlineBookingDisabled(t *testing.T) {
	repo := newFakeRepo()
	appt := &fakeAppointmentCreator{}
	svc := newDevService(repo, appt, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{"feature.online_booking_enabled": false},
	}))

	_, err := svc.CreateAppointment("", me, CreateAppointmentRequest{
		StoreID: 1, PetID: 2, ScheduledStart: time.Date(2031, 6, 3, 2, 0, 0, 0, time.UTC), ServiceOfferingID: 8,
	})
	if err == nil {
		t.Fatal("expected online booking disabled error")
	}
	if appt.req.StoreID != 0 {
		t.Fatalf("appointment should not be created when online booking is disabled: %#v", appt.req)
	}
}

func TestCancelAppointmentRejectsLateCancellation(t *testing.T) {
	svc := newDevService(newFakeRepo(), &fakeLateCancelAppointmentService{
		appt: &appointment.Appointment{ID: 99, StoreID: 1, CustomerID: int64Ptr(1), ScheduledStart: time.Now().UTC().Add(90 * time.Minute)},
	})

	err := svc.CancelAppointment("", me, 1, 99, time.Now().UTC())
	if err == nil {
		t.Fatal("expected late cancellation error")
	}
}

func TestCancelAppointmentUsesConfiguredDeadline(t *testing.T) {
	svc := newDevService(newFakeRepo(), &fakeLateCancelAppointmentService{
		appt: &appointment.Appointment{ID: 99, StoreID: 1, CustomerID: int64Ptr(1), ScheduledStart: time.Now().UTC().Add(90 * time.Minute)},
	}, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{"appointment.cancel_deadline_hours": float64(1)},
	}))

	err := svc.CancelAppointment("", me, 1, 99, time.Now().UTC())
	if err != nil {
		t.Fatalf("CancelAppointment error = %v", err)
	}
}

type fakeLateCancelAppointmentService struct {
	appt        *appointment.Appointment
	transitions int
}

func (f *fakeLateCancelAppointmentService) Create(tenantID int64, req appointment.CreateAppointmentRequest) (*appointment.Appointment, error) {
	return nil, errors.New("not used")
}

func (f *fakeLateCancelAppointmentService) GetByID(tenantID, id, storeID int64) (*appointment.Appointment, error) {
	return f.appt, nil
}

func (f *fakeLateCancelAppointmentService) Transition(tenantID, id, storeID int64, action string) error {
	f.transitions++
	return nil
}

func TestMockLoginIssuesVerifiableToken(t *testing.T) {
	svc := newDevService(newFakeRepo(), nil, WithTokenSecret(testSecret))

	resp, err := svc.Login("", LoginRequest{Code: "mock-openid-001", StoreID: 1})
	if err != nil {
		t.Fatalf("Login error = %v", err)
	}
	got, err := svc.ParseCustomerToken(resp.Token)
	if err != nil || got.CustomerID != resp.CustomerID || got.TenantID != 1 {
		t.Fatalf("ParseCustomerToken = %+v, %v; want customer %d of tenant 1", got, err, resp.CustomerID)
	}
}

func TestParseCustomerTokenRejectsForgedTokens(t *testing.T) {
	svc := newDevService(newFakeRepo(), nil, WithTokenSecret(testSecret))
	other := newDevService(newFakeRepo(), nil, WithTokenSecret("another-secret"))
	forged, err := other.issueCustomerToken(1, 1)
	if err != nil {
		t.Fatalf("issueCustomerToken error = %v", err)
	}

	for _, tok := range []string{"mock-wx-1", "1", "", forged} {
		if _, err := svc.ParseCustomerToken(tok); err == nil {
			t.Fatalf("ParseCustomerToken(%q) accepted a forged token", tok)
		}
	}
}

func TestCustomerTokenRequiresSecret(t *testing.T) {
	svc := newDevService(newFakeRepo(), nil)
	if _, err := svc.Login("", LoginRequest{Code: "x", StoreID: 1}); err == nil {
		t.Fatal("Login without a token secret should fail")
	}
}

func TestCancelAppointmentRejectsOtherCustomersAppointment(t *testing.T) {
	appts := &fakeLateCancelAppointmentService{
		appt: &appointment.Appointment{ID: 99, StoreID: 1, CustomerID: int64Ptr(7), ScheduledStart: time.Now().UTC().Add(48 * time.Hour)},
	}
	svc := newDevService(newFakeRepo(), appts)

	if err := svc.CancelAppointment("", me, 1, 99, time.Now().UTC()); err == nil {
		t.Fatal("expected error when cancelling another customer's appointment")
	}
	if appts.transitions != 0 {
		t.Fatalf("appointment was transitioned %d times, want 0", appts.transitions)
	}
}

func TestCreateAppointmentRejectsOtherCustomersPet(t *testing.T) {
	repo := newFakeRepo()
	repo.petOwners[5] = 7
	appt := &fakeAppointmentCreator{}
	svc := newDevService(repo, appt)

	for _, petID := range []int64{5, 404} {
		_, err := svc.CreateAppointment("", me, CreateAppointmentRequest{
			StoreID: 1, PetID: petID, ScheduledStart: time.Date(2031, 6, 3, 2, 0, 0, 0, time.UTC), ServiceOfferingID: 8,
		})
		if err == nil {
			t.Fatalf("pet %d: expected ownership error", petID)
		}
	}
	if appt.req.StoreID != 0 {
		t.Fatalf("appointment should not be created: %#v", appt.req)
	}
}

func TestLoginKeepsTenantsApart(t *testing.T) {
	repo := newFakeRepo()
	svc := newDevService(repo, nil, WithTokenSecret(testSecret))

	a, err := svc.Login("", LoginRequest{Code: "same-openid", StoreID: 1})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Login("", LoginRequest{Code: "same-openid", StoreID: 2})
	if err != nil {
		t.Fatal(err)
	}
	if a.CustomerID == b.CustomerID {
		t.Fatal("one openid in two tenants must be two customers")
	}
	whoB, _ := svc.ParseCustomerToken(b.Token)
	if whoB.TenantID != 2 || repo.customers[1].TenantID != 2 {
		t.Fatalf("tenant 2 login: token tenant %d, customer tenant %d", whoB.TenantID, repo.customers[1].TenantID)
	}
	again, _ := svc.Login("", LoginRequest{Code: "same-openid", StoreID: 1})
	if again.CustomerID != a.CustomerID {
		t.Fatal("logging in again created another customer")
	}
	if _, err := svc.Login("", LoginRequest{Code: "x", StoreID: 404}); err == nil {
		t.Fatal("login at an unknown store succeeded")
	}
}

func TestCustomerCannotUseAnotherTenantsStore(t *testing.T) {
	appt := &fakeAppointmentCreator{}
	svc := newDevService(newFakeRepo(), appt)
	start := time.Date(2031, 6, 3, 2, 0, 0, 0, time.UTC)

	_, err := svc.CreateAppointment("", me, CreateAppointmentRequest{StoreID: 2, PetID: 2, ScheduledStart: start, ServiceOfferingID: 8})
	if err == nil || appt.req.StoreID != 0 {
		t.Fatalf("booking at another tenant's store: err=%v req=%#v", err, appt.req)
	}
	_, missing := svc.CreateAppointment("", me, CreateAppointmentRequest{StoreID: 404, PetID: 2, ScheduledStart: start, ServiceOfferingID: 8})
	if err.Error() != missing.Error() {
		t.Fatalf("another tenant's store (%v) must look like a missing one (%v)", err, missing)
	}

	cancel := &fakeLateCancelAppointmentService{appt: &appointment.Appointment{ID: 99, StoreID: 2, CustomerID: int64Ptr(1),
		ScheduledStart: time.Now().UTC().Add(48 * time.Hour)}}
	if err := newDevService(newFakeRepo(), cancel).CancelAppointment("", me, 2, 99, time.Now().UTC()); err == nil || cancel.transitions != 0 {
		t.Fatalf("cancel at another tenant's store: err=%v transitions=%d", err, cancel.transitions)
	}

	if _, err := svc.CreateAppointment("", me, CreateAppointmentRequest{StoreID: 1, PetID: 2, ScheduledStart: start, ServiceOfferingID: 8}); err != nil {
		t.Fatal(err)
	}
	if appt.tenantID != 1 {
		t.Fatalf("appointment created in tenant %d, want 1", appt.tenantID)
	}
}

func TestCustomerTokenWithoutTenantIsRefused(t *testing.T) {
	svc := newDevService(newFakeRepo(), nil, WithTokenSecret(testSecret))
	old, err := svc.issueCustomerToken(0, 5)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ParseCustomerToken(old); err == nil {
		t.Fatal("a token without tenant was accepted")
	}
}

// newDevService is the service as in development: requests without an AppID
// and logins without a configured mini-program are allowed.
func newDevService(repo Repository, appointments AppointmentCreator, opts ...Option) *Service {
	return NewService(repo, appointments, append(opts, WithDevLogin(true))...)
}
