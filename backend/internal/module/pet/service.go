package pet

import (
	"sort"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/apperr"
)

// Service handles pet business logic.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// CalculateAge computes age in years and months from a birthday relative to a reference date.
func CalculateAge(birthday, reference time.Time) (years int, months int) {
	if birthday.IsZero() {
		return 0, 0
	}
	y, m, d := birthday.Date()
	ry, rm, rd := reference.Date()
	years = ry - y
	months = int(rm) - int(m)
	if rd < d {
		months--
	}
	if months < 0 {
		years--
		months += 12
	}
	if years < 0 {
		years = 0
		months = 0
	}
	return
}

// Create creates a new pet.
func (s *Service) Create(tenantID int64, req CreatePetRequest) (*Pet, error) {
	// The owner must be one of this tenant's customers; another tenant's
	// customer looks exactly like a missing one.
	ok, err := s.repo.CustomerExists(tenantID, req.CustomerID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if !ok {
		return nil, apperr.NotFound("会员不存在")
	}
	p := &Pet{
		TenantID:   tenantID,
		CustomerID: req.CustomerID,
		Name:       req.Name,
		Species:    req.Species,
		Breed:      req.Breed,
		Gender:     req.Gender,
		Neutered:   req.Neutered,
		Birthday:   req.Birthday,
		WeightG:    req.WeightG,
		Color:      req.Color,
		ChipNo:     req.ChipNo,
		BloodType:  req.BloodType,
		Note:       req.Note,
		Status:     1,
	}
	if p.AvatarText == "" && len(req.Name) > 0 {
		p.AvatarText = string([]rune(req.Name)[0])
	}
	if err := s.repo.Create(tenantID, p); err != nil {
		return nil, apperr.Internal(err)
	}
	return p, nil
}

// GetDetail returns a pet with age, health records, and weight records.
func (s *Service) GetDetail(tenantID, id int64) (*PetDetailResponse, error) {
	p, err := s.repo.FindByID(tenantID, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.NotFound("宠物不存在")
		}
		return nil, apperr.Internal(err)
	}

	var birthday time.Time
	if p.Birthday != nil {
		birthday = *p.Birthday
	}
	years, months := CalculateAge(birthday, time.Now())

	health, _ := s.repo.FindHealthRecords(tenantID, id)
	weights, _ := s.repo.FindWeightRecords(tenantID, id)
	if health == nil {
		health = []HealthRecord{}
	}
	if weights == nil {
		weights = []WeightRecord{}
	}

	return &PetDetailResponse{
		Pet:           p,
		AgeYears:      years,
		AgeMonths:     months,
		HealthRecords: health,
		WeightRecords: weights,
	}, nil
}

// AddHealthRecord adds a health record to a pet.
func (s *Service) AddHealthRecord(tenantID, petID int64, req HealthRecordRequest) error {
	_, err := s.repo.FindByID(tenantID, petID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.NotFound("宠物不存在")
		}
		return apperr.Internal(err)
	}

	hr := &HealthRecord{TenantID: tenantID, PetID: petID, Type: req.Type, Title: req.Title, Detail: req.Detail}

	if req.PerformedAt != "" {
		t, err := time.Parse("2006-01-02", req.PerformedAt)
		if err == nil {
			hr.PerformedAt = &t
		}
	}
	if req.NextDueAt != "" {
		t, err := time.Parse("2006-01-02", req.NextDueAt)
		if err == nil {
			hr.NextDueAt = &t
		}
	}
	if req.OperatorID > 0 {
		opID := req.OperatorID
		hr.OperatorID = &opID
	}

	return s.repo.CreateHealthRecord(tenantID, hr)
}

// AddWeightRecord records a new weight measurement and updates the pet's latest weight.
// AddWeightRecord records a weight. recordedAt is the day it was weighed
// (YYYY-MM-DD, the store's date as the admin sends it); when empty, the
// server's current date is used.
func (s *Service) AddWeightRecord(tenantID, petID int64, weightG int, recordedAt string) error {
	day := time.Now()
	if recordedAt != "" {
		t, err := time.Parse("2006-01-02", recordedAt)
		if err != nil {
			return apperr.BadRequest("记录日期格式应为 YYYY-MM-DD")
		}
		day = t
	}

	p, err := s.repo.FindByID(tenantID, petID)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return apperr.NotFound("宠物不存在")
		}
		return apperr.Internal(err)
	}

	wr := &WeightRecord{TenantID: tenantID, PetID: petID, WeightG: weightG, RecordedAt: day}
	if err := s.repo.CreateWeightRecord(tenantID, wr); err != nil {
		return apperr.Internal(err)
	}

	p.WeightG = weightG
	return s.repo.Update(tenantID, p)
}

// ListByCustomer returns all pets for a customer.
func (s *Service) ListByCustomer(tenantID, customerID int64) ([]Pet, error) {
	return s.repo.ListByCustomer(tenantID, customerID)
}

func (s *Service) GetConsumptionHistory(tenantID, petID int64) ([]ConsumptionRecord, error) {
	if _, err := s.repo.FindByID(tenantID, petID); err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, apperr.NotFound("宠物不存在")
		}
		return nil, apperr.Internal(err)
	}
	rows, err := s.repo.FindConsumptionRecords(tenantID, petID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if rows == nil {
		return []ConsumptionRecord{}, nil
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].OccurredAt.After(rows[j].OccurredAt)
	})
	return rows, nil
}
