package pet

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
)

type mockRepo struct {
	pets          map[int64]*Pet
	customers     map[int64]int64 // customer ID -> tenant ID
	healthRecords map[int64][]HealthRecord
	weightRecords map[int64][]WeightRecord
	consumption   map[int64][]ConsumptionRecord
	nextPetID     int64
	nextHealthID  int64
	nextWeightID  int64
	findErr       error
	createErr     error
}

func newMockRepo() *mockRepo {
	return &mockRepo{
		pets:          make(map[int64]*Pet),
		customers:     map[int64]int64{1: 1},
		healthRecords: make(map[int64][]HealthRecord),
		weightRecords: make(map[int64][]WeightRecord),
		consumption:   make(map[int64][]ConsumptionRecord),
		nextPetID:     1, nextHealthID: 1, nextWeightID: 1,
	}
}

func (m *mockRepo) Create(tenantID int64, p *Pet) error {
	p.TenantID = tenantID
	p.ID = m.nextPetID
	m.nextPetID++
	m.pets[p.ID] = p
	return m.createErr
}
func (m *mockRepo) FindByID(tenantID, id int64) (*Pet, error) {
	p, ok := m.pets[id]
	if !ok || p.TenantID != tenantID {
		return nil, gorm.ErrRecordNotFound
	}
	return p, m.findErr
}
func (m *mockRepo) Update(tenantID int64, p *Pet) error {
	if existing, ok := m.pets[p.ID]; ok && existing.TenantID == tenantID {
		m.pets[p.ID] = p
	}
	return nil
}
func (m *mockRepo) ListByCustomer(tenantID, customerID int64) ([]Pet, error) {
	var list []Pet
	for _, p := range m.pets {
		if p.CustomerID == customerID && p.TenantID == tenantID {
			list = append(list, *p)
		}
	}
	return list, nil
}
func (m *mockRepo) CustomerExists(tenantID, customerID int64) (bool, error) {
	t, ok := m.customers[customerID]
	return ok && t == tenantID, nil
}
func (m *mockRepo) CreateHealthRecord(tenantID int64, r *HealthRecord) error {
	r.TenantID = tenantID
	r.ID = m.nextHealthID
	m.nextHealthID++
	m.healthRecords[r.PetID] = append(m.healthRecords[r.PetID], *r)
	return nil
}
func (m *mockRepo) FindHealthRecords(tenantID, petID int64) ([]HealthRecord, error) {
	var out []HealthRecord
	for _, r := range m.healthRecords[petID] {
		if r.TenantID == tenantID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *mockRepo) CreateWeightRecord(tenantID int64, r *WeightRecord) error {
	r.TenantID = tenantID
	r.ID = m.nextWeightID
	m.nextWeightID++
	m.weightRecords[r.PetID] = append(m.weightRecords[r.PetID], *r)
	return nil
}
func (m *mockRepo) FindWeightRecords(tenantID, petID int64) ([]WeightRecord, error) {
	var out []WeightRecord
	for _, r := range m.weightRecords[petID] {
		if r.TenantID == tenantID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *mockRepo) FindConsumptionRecords(tenantID, petID int64) ([]ConsumptionRecord, error) {
	if p, ok := m.pets[petID]; !ok || p.TenantID != tenantID {
		return nil, nil
	}
	return m.consumption[petID], nil
}

func TestCalculateAge(t *testing.T) {
	birthday := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	years, months := CalculateAge(birthday, now)
	if years != 2 {
		t.Errorf("years = %d, want 2", years)
	}
	if months < 4 || months > 5 {
		t.Errorf("months = %d, want 4-5", months)
	}
}

func TestCalculateAgeNoBirthday(t *testing.T) {
	years, months := CalculateAge(time.Time{}, time.Now())
	if years != 0 {
		t.Errorf("years = %d, want 0 for no birthday", years)
	}
	_ = months
}

func TestCreatePet(t *testing.T) {
	repo := newMockRepo()
	svc := NewService(repo)

	birthday := time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC)
	p, err := svc.Create(1, CreatePetRequest{
		CustomerID: 1, Name: "布丁", Species: 1, Breed: "比熊犬",
		Gender: 1, Birthday: &birthday, WeightG: 5200, ChipNo: "15600218843",
	})
	if err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	if p.Name != "布丁" {
		t.Errorf("Name = %q", p.Name)
	}
	if p.Status != 1 {
		t.Errorf("Status = %d, want 1", p.Status)
	}
}

func TestAddHealthRecord(t *testing.T) {
	repo := newMockRepo()
	repo.pets[1] = &Pet{ID: 1, TenantID: 1, Name: "布丁"}
	svc := NewService(repo)

	err := svc.AddHealthRecord(1, 1, HealthRecordRequest{
		Type: "vaccine", Title: "狂犬+八联",
		PerformedAt: "2026-03-12", NextDueAt: "2026-09-12",
	})
	if err != nil {
		t.Fatalf("AddHealthRecord() error: %v", err)
	}
	records := repo.healthRecords[1]
	if len(records) != 1 {
		t.Fatalf("records count = %d, want 1", len(records))
	}
	if records[0].Type != "vaccine" {
		t.Errorf("type = %q", records[0].Type)
	}
}

func TestAddWeightRecord(t *testing.T) {
	repo := newMockRepo()
	repo.pets[1] = &Pet{ID: 1, TenantID: 1, Name: "布丁", WeightG: 5000}
	svc := NewService(repo)

	err := svc.AddWeightRecord(1, 1, 5200, "")
	if err != nil {
		t.Fatalf("AddWeightRecord() error: %v", err)
	}
	if repo.pets[1].WeightG != 5200 {
		t.Errorf("WeightG = %d, want 5200 (updated)", repo.pets[1].WeightG)
	}
}

func TestGetConsumptionHistory(t *testing.T) {
	repo := newMockRepo()
	repo.pets[1] = &Pet{ID: 1, TenantID: 1, Name: "布丁"}
	repo.consumption[1] = []ConsumptionRecord{
		{
			Type:       "appointment",
			SourceID:   10,
			OccurredAt: time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
			Title:      "全套SPA",
			Amount:     26800,
			Status:     "completed",
		},
		{
			Type:       "boarding",
			SourceID:   20,
			OccurredAt: time.Date(2026, 6, 3, 18, 0, 0, 0, time.UTC),
			Title:      "寄养服务",
			Amount:     50400,
			Status:     "checked_out",
		},
	}
	svc := NewService(repo)

	rows, err := svc.GetConsumptionHistory(1, 1)
	if err != nil {
		t.Fatalf("GetConsumptionHistory() error: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].Type != "boarding" || rows[0].SourceID != 20 {
		t.Fatalf("first row = %#v, want latest boarding row", rows[0])
	}
	if rows[1].Type != "appointment" || rows[1].SourceID != 10 {
		t.Fatalf("second row = %#v, want older appointment row", rows[1])
	}
}

func TestAddWeightRecordUsesGivenDay(t *testing.T) {
	repo := newMockRepo()
	repo.pets[1] = &Pet{ID: 1, TenantID: 1, Name: "布丁", WeightG: 5000}
	svc := NewService(repo)

	if err := svc.AddWeightRecord(1, 1, 5300, "2030-01-07"); err != nil {
		t.Fatalf("AddWeightRecord() error: %v", err)
	}
	got := repo.weightRecords[1]
	if len(got) != 1 || got[0].RecordedAt.Format("2006-01-02") != "2030-01-07" {
		t.Fatalf("weight records = %+v, want one on 2030-01-07", got)
	}
}

func TestAddWeightRecordRejectsBadDay(t *testing.T) {
	repo := newMockRepo()
	repo.pets[1] = &Pet{ID: 1, TenantID: 1, Name: "布丁", WeightG: 5000}
	svc := NewService(repo)

	if err := svc.AddWeightRecord(1, 1, 5300, "07/01/2030"); err == nil {
		t.Fatal("expected an error for a malformed date")
	}
	if len(repo.weightRecords[1]) != 0 || repo.pets[1].WeightG != 5000 {
		t.Fatal("nothing should be saved for a malformed date")
	}
}

// --- Tenant isolation tests ---

func TestCreatePetRejectsOtherTenantCustomer(t *testing.T) {
	repo := newMockRepo()
	repo.customers[7] = 2 // customer 7 belongs to tenant 2
	svc := NewService(repo)

	_, errOther := svc.Create(1, CreatePetRequest{CustomerID: 7, Name: "布丁"})
	_, errMissing := svc.Create(1, CreatePetRequest{CustomerID: 999, Name: "布丁"})
	var ae *apperr.AppError
	if !errors.As(errOther, &ae) || ae.HTTPStatus != http.StatusNotFound {
		t.Fatalf("create for other tenant's customer err = %v, want not found", errOther)
	}
	if errMissing == nil || errOther.Error() != errMissing.Error() {
		t.Fatalf("other tenant's customer must look missing: %v vs %v", errOther, errMissing)
	}
	if len(repo.pets) != 0 {
		t.Fatalf("pets created = %d, want 0", len(repo.pets))
	}

	p, err := svc.Create(2, CreatePetRequest{CustomerID: 7, Name: "团子"})
	if err != nil {
		t.Fatalf("create in own tenant err = %v", err)
	}
	if p.TenantID != 2 {
		t.Fatalf("pet tenant = %d, want 2", p.TenantID)
	}
}

func TestOtherTenantPetIsNotFound(t *testing.T) {
	repo := newMockRepo()
	repo.pets[5] = &Pet{ID: 5, TenantID: 2, CustomerID: 7, Name: "团子", WeightG: 4000}
	repo.consumption[5] = []ConsumptionRecord{{Type: "appointment", SourceID: 1}}
	svc := NewService(repo)

	notFound := func(name string, err error) {
		t.Helper()
		var ae *apperr.AppError
		if !errors.As(err, &ae) || ae.HTTPStatus != http.StatusNotFound {
			t.Fatalf("%s across tenants err = %v, want not found", name, err)
		}
	}
	_, err := svc.GetDetail(1, 5)
	notFound("GetDetail", err)
	_, err = svc.GetConsumptionHistory(1, 5)
	notFound("GetConsumptionHistory", err)
	notFound("AddHealthRecord", svc.AddHealthRecord(1, 5, HealthRecordRequest{Type: "vaccine", Title: "x"}))
	notFound("AddWeightRecord", svc.AddWeightRecord(1, 5, 9000, ""))

	if repo.pets[5].WeightG != 4000 || len(repo.healthRecords[5]) != 0 || len(repo.weightRecords[5]) != 0 {
		t.Fatal("other tenant's pet was modified")
	}
	if list, _ := svc.ListByCustomer(1, 7); len(list) != 0 {
		t.Fatalf("ListByCustomer across tenants = %v, want empty", list)
	}

	if err := svc.AddHealthRecord(2, 5, HealthRecordRequest{Type: "vaccine", Title: "狂犬"}); err != nil {
		t.Fatalf("AddHealthRecord in own tenant err = %v", err)
	}
	if got := repo.healthRecords[5]; len(got) != 1 || got[0].TenantID != 2 {
		t.Fatalf("health records = %#v, want one for tenant 2", got)
	}
}
