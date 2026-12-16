package wx

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/module/appointment"
	"pawprint/backend/internal/module/member"
)

type fakeRepo struct {
	customer  *member.Customer
	offering  *ServiceOffering
	petOwners map[int64]int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		offering:  &ServiceOffering{ID: 8, Name: "全套SPA", Price: 26800, DurationMin: 90},
		petOwners: map[int64]int64{2: 1},
	}
}

func (f *fakeRepo) FindPetOwnerID(petID int64) (int64, error) {
	owner, ok := f.petOwners[petID]
	if !ok {
		return 0, gorm.ErrRecordNotFound
	}
	return owner, nil
}

const testSecret = "test-wx-secret"

func int64Ptr(v int64) *int64 { return &v }

func (f *fakeRepo) FindCustomerByOpenID(openID string) (*member.Customer, error) {
	if f.customer == nil {
		return nil, gorm.ErrRecordNotFound
	}
	return f.customer, nil
}

func (f *fakeRepo) CreateCustomer(c *member.Customer) error {
	c.ID = 1
	f.customer = c
	return nil
}

func (f *fakeRepo) ListBookableOfferings(storeID int64) ([]ServiceOffering, error) {
	return []ServiceOffering{*f.offering}, nil
}

func (f *fakeRepo) FindOffering(id, storeID int64) (*ServiceOffering, error) {
	if f.offering == nil || f.offering.ID != id {
		return nil, gorm.ErrRecordNotFound
	}
	return f.offering, nil
}

type fakeAppointmentCreator struct {
	req appointment.CreateAppointmentRequest
}

func (f *fakeAppointmentCreator) Create(req appointment.CreateAppointmentRequest) (*appointment.Appointment, error) {
	f.req = req
	return &appointment.Appointment{ID: 99, StoreID: req.StoreID, CustomerID: &req.CustomerID, Source: req.Source}, nil
}

type fakeSettingsProvider struct {
	settings map[string]interface{}
	err      error
}

func (f fakeSettingsProvider) GetAll(storeID int64) (map[string]interface{}, error) {
	return f.settings, f.err
}

func TestMockLoginCreatesCustomerForCode(t *testing.T) {
	repo := newFakeRepo()
	svc := NewService(repo, nil, WithTokenSecret(testSecret))

	resp, err := svc.MockLogin(LoginRequest{Code: "mock-openid-001", StoreID: 1})
	if err != nil {
		t.Fatalf("MockLogin error = %v", err)
	}
	if resp.CustomerID == 0 || resp.Token == "" {
		t.Fatalf("response = %#v", resp)
	}
	if repo.customer.Source != 2 {
		t.Fatalf("customer source = %d, want 2", repo.customer.Source)
	}
}

func TestCreateAppointmentUsesAppointmentRules(t *testing.T) {
	repo := newFakeRepo()
	appt := &fakeAppointmentCreator{}
	svc := NewService(repo, appt)
	start := time.Date(2026, 6, 3, 10, 0, 0, 0, time.UTC)

	_, err := svc.CreateAppointment(1, CreateAppointmentRequest{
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
	svc := NewService(repo, appt, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{"feature.online_booking_enabled": false},
	}))

	_, err := svc.CreateAppointment(1, CreateAppointmentRequest{
		StoreID: 1, PetID: 2, ScheduledStart: time.Date(2026, 6, 3, 10, 0, 0, 0, time.UTC), ServiceOfferingID: 8,
	})
	if err == nil {
		t.Fatal("expected online booking disabled error")
	}
	if appt.req.StoreID != 0 {
		t.Fatalf("appointment should not be created when online booking is disabled: %#v", appt.req)
	}
}

func TestCancelAppointmentRejectsLateCancellation(t *testing.T) {
	svc := NewService(newFakeRepo(), &fakeLateCancelAppointmentService{
		appt: &appointment.Appointment{ID: 99, StoreID: 1, CustomerID: int64Ptr(1), ScheduledStart: time.Now().UTC().Add(90 * time.Minute)},
	})

	err := svc.CancelAppointment(1, 1, 99, time.Now().UTC())
	if err == nil {
		t.Fatal("expected late cancellation error")
	}
}

func TestCancelAppointmentUsesConfiguredDeadline(t *testing.T) {
	svc := NewService(newFakeRepo(), &fakeLateCancelAppointmentService{
		appt: &appointment.Appointment{ID: 99, StoreID: 1, CustomerID: int64Ptr(1), ScheduledStart: time.Now().UTC().Add(90 * time.Minute)},
	}, WithSettings(fakeSettingsProvider{
		settings: map[string]interface{}{"appointment.cancel_deadline_hours": float64(1)},
	}))

	err := svc.CancelAppointment(1, 1, 99, time.Now().UTC())
	if err != nil {
		t.Fatalf("CancelAppointment error = %v", err)
	}
}

type fakeLateCancelAppointmentService struct {
	appt        *appointment.Appointment
	transitions int
}

func (f *fakeLateCancelAppointmentService) Create(req appointment.CreateAppointmentRequest) (*appointment.Appointment, error) {
	return nil, errors.New("not used")
}

func (f *fakeLateCancelAppointmentService) GetByID(id, storeID int64) (*appointment.Appointment, error) {
	return f.appt, nil
}

func (f *fakeLateCancelAppointmentService) Transition(id, storeID int64, action string) error {
	f.transitions++
	return nil
}

func TestMockLoginIssuesVerifiableToken(t *testing.T) {
	svc := NewService(newFakeRepo(), nil, WithTokenSecret(testSecret))

	resp, err := svc.MockLogin(LoginRequest{Code: "mock-openid-001", StoreID: 1})
	if err != nil {
		t.Fatalf("MockLogin error = %v", err)
	}
	got, err := svc.ParseCustomerToken(resp.Token)
	if err != nil || got != resp.CustomerID {
		t.Fatalf("ParseCustomerToken = %d, %v; want %d", got, err, resp.CustomerID)
	}
}

func TestParseCustomerTokenRejectsForgedTokens(t *testing.T) {
	svc := NewService(newFakeRepo(), nil, WithTokenSecret(testSecret))
	other := NewService(newFakeRepo(), nil, WithTokenSecret("another-secret"))
	forged, err := other.issueCustomerToken(1)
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
	svc := NewService(newFakeRepo(), nil)
	if _, err := svc.MockLogin(LoginRequest{Code: "x", StoreID: 1}); err == nil {
		t.Fatal("MockLogin without a token secret should fail")
	}
}

func TestCancelAppointmentRejectsOtherCustomersAppointment(t *testing.T) {
	appts := &fakeLateCancelAppointmentService{
		appt: &appointment.Appointment{ID: 99, StoreID: 1, CustomerID: int64Ptr(7), ScheduledStart: time.Now().UTC().Add(48 * time.Hour)},
	}
	svc := NewService(newFakeRepo(), appts)

	if err := svc.CancelAppointment(1, 1, 99, time.Now().UTC()); err == nil {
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
	svc := NewService(repo, appt)

	for _, petID := range []int64{5, 404} {
		_, err := svc.CreateAppointment(1, CreateAppointmentRequest{
			StoreID: 1, PetID: petID, ScheduledStart: time.Date(2026, 6, 3, 10, 0, 0, 0, time.UTC), ServiceOfferingID: 8,
		})
		if err == nil {
			t.Fatalf("pet %d: expected ownership error", petID)
		}
	}
	if appt.req.StoreID != 0 {
		t.Fatalf("appointment should not be created: %#v", appt.req)
	}
}
