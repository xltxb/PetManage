package analytics

import (
	"time"

	"pawprint/backend/internal/pkg/apperr"
)

// Service handles analytics business logic.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// GetRevenueTrend returns monthly revenue for the last N months.
func (s *Service) GetRevenueTrend(tenantID, storeID int64, months int) ([]RevenueTrendPoint, error) {
	if months <= 0 {
		months = 12
	}
	result, err := s.repo.GetRevenueTrend(tenantID, storeID, months)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if result == nil {
		result = []RevenueTrendPoint{}
	}
	return result, nil
}

// GetServiceBreakdown returns service category revenue shares.
func (s *Service) GetServiceBreakdown(tenantID, storeID int64, start, end time.Time) ([]ServiceBreakdown, error) {
	result, err := s.repo.GetServiceBreakdown(tenantID, storeID, start, end)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if result == nil {
		result = []ServiceBreakdown{}
	}
	return result, nil
}

// GetPeakHours returns hourly booking/settlement distribution.
func (s *Service) GetPeakHours(tenantID, storeID int64, start, end time.Time) ([]PeakHourPoint, error) {
	result, err := s.repo.GetPeakHours(tenantID, storeID, start, end)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if result == nil {
		result = []PeakHourPoint{}
	}
	return result, nil
}

// GetRetentionFunnel returns customer visit frequency distribution.
func (s *Service) GetRetentionFunnel(tenantID, storeID int64) ([]RetentionBucket, error) {
	result, err := s.repo.GetRetentionFunnel(tenantID, storeID)
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if result == nil {
		result = []RetentionBucket{}
	}
	return result, nil
}

// GetReport returns the full analytics report, limited to tenantID.
func (s *Service) GetReport(tenantID, storeID int64, start, end time.Time) (*AnalyticsReport, error) {
	if tenantID <= 0 {
		return nil, apperr.BadRequest("缺少商户信息")
	}
	trend, _ := s.GetRevenueTrend(tenantID, storeID, 12)
	breakdown, _ := s.GetServiceBreakdown(tenantID, storeID, start, end)
	peaks, _ := s.GetPeakHours(tenantID, storeID, start, end)
	funnel, _ := s.GetRetentionFunnel(tenantID, storeID)

	return &AnalyticsReport{
		RevenueTrend:     trend,
		ServiceBreakdown: breakdown,
		PeakHours:        peaks,
		RetentionFunnel:  funnel,
	}, nil
}
