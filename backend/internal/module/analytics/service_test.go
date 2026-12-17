package analytics

import (
	"testing"
	"time"
)

type mockRepo struct {
	revenueTrend     []RevenueTrendPoint
	serviceBreakdown []ServiceBreakdown
	peakHours        []PeakHourPoint
	retentionFunnel  []RetentionBucket

	// tenantID, when non-zero, is the only tenant whose data this fake holds;
	// queries for any other tenant see an empty database.
	tenantID   int64
	seenTenant []int64
}

func (m *mockRepo) visible(tenantID int64) bool {
	m.seenTenant = append(m.seenTenant, tenantID)
	return m.tenantID == 0 || m.tenantID == tenantID
}

func (m *mockRepo) GetRevenueTrend(tenantID, storeID int64, months int) ([]RevenueTrendPoint, error) {
	if !m.visible(tenantID) {
		return nil, nil
	}
	return m.revenueTrend, nil
}
func (m *mockRepo) GetServiceBreakdown(tenantID, storeID int64, start, end time.Time) ([]ServiceBreakdown, error) {
	if !m.visible(tenantID) {
		return nil, nil
	}
	return m.serviceBreakdown, nil
}
func (m *mockRepo) GetPeakHours(tenantID, storeID int64, start, end time.Time) ([]PeakHourPoint, error) {
	if !m.visible(tenantID) {
		return nil, nil
	}
	return m.peakHours, nil
}
func (m *mockRepo) GetRetentionFunnel(tenantID, storeID int64) ([]RetentionBucket, error) {
	if !m.visible(tenantID) {
		return nil, nil
	}
	return m.retentionFunnel, nil
}

func TestGetRevenueTrend(t *testing.T) {
	repo := &mockRepo{
		revenueTrend: []RevenueTrendPoint{
			{Month: "2026-01", Amount: 500000},
			{Month: "2026-02", Amount: 480000},
		},
	}
	svc := NewService(repo)
	result, err := svc.GetRevenueTrend(1, 1, 12)
	if err != nil {
		t.Fatalf("GetRevenueTrend() error: %v", err)
	}
	if len(result) != 2 {
		t.Errorf("length = %d, want 2", len(result))
	}
}

func TestGetServiceBreakdown(t *testing.T) {
	repo := &mockRepo{
		serviceBreakdown: []ServiceBreakdown{
			{CategoryName: "美容", Amount: 300000, Percentage: 45.5},
			{CategoryName: "洗护", Amount: 200000, Percentage: 30.3},
		},
	}
	svc := NewService(repo)
	result, err := svc.GetServiceBreakdown(1, 1, time.Now().AddDate(-1, 0, 0), time.Now())
	if err != nil {
		t.Fatalf("GetServiceBreakdown() error: %v", err)
	}
	if len(result) != 2 {
		t.Errorf("length = %d, want 2", len(result))
	}
}

func TestGetRetentionFunnel(t *testing.T) {
	repo := &mockRepo{
		retentionFunnel: []RetentionBucket{
			{Bucket: "1次", Count: 30},
			{Bucket: "2-3次", Count: 20},
			{Bucket: "4-6次", Count: 10},
			{Bucket: "7次+", Count: 5},
		},
	}
	svc := NewService(repo)
	result, err := svc.GetRetentionFunnel(1, 1)
	if err != nil {
		t.Fatalf("GetRetentionFunnel() error: %v", err)
	}
	if len(result) != 4 {
		t.Errorf("length = %d, want 4", len(result))
	}
}

func TestGetReportRequiresTenantID(t *testing.T) {
	svc := NewService(&mockRepo{})
	if _, err := svc.GetReport(0, 1, time.Now().AddDate(-1, 0, 0), time.Now()); err == nil {
		t.Fatal("expected error for tenantID=0")
	}
}

func TestGetReportHidesOtherTenantsData(t *testing.T) {
	repo := &mockRepo{
		tenantID:         1,
		revenueTrend:     []RevenueTrendPoint{{Month: "2026-01", Amount: 500000}},
		serviceBreakdown: []ServiceBreakdown{{CategoryName: "美容", Amount: 300000, Percentage: 100}},
		peakHours:        []PeakHourPoint{{Hour: 10, Count: 4}},
		retentionFunnel:  []RetentionBucket{{Bucket: "1次", Count: 30}},
	}
	svc := NewService(repo)

	// Wildcard store (0) for tenant 2 must not see tenant 1's data.
	report, err := svc.GetReport(2, 0, time.Now().AddDate(-1, 0, 0), time.Now())
	if err != nil {
		t.Fatalf("GetReport() error: %v", err)
	}
	if len(report.RevenueTrend) != 0 || len(report.ServiceBreakdown) != 0 ||
		len(report.PeakHours) != 0 || len(report.RetentionFunnel) != 0 {
		t.Errorf("other tenant's data leaked: %+v", report)
	}
	if len(repo.seenTenant) != 4 {
		t.Fatalf("repository called %d times, want 4", len(repo.seenTenant))
	}
	for i, id := range repo.seenTenant {
		if id != 2 {
			t.Errorf("call %d got tenantID %d, want 2", i, id)
		}
	}

	own, err := svc.GetReport(1, 0, time.Now().AddDate(-1, 0, 0), time.Now())
	if err != nil {
		t.Fatalf("GetReport() error: %v", err)
	}
	if len(own.RevenueTrend) != 1 || len(own.RetentionFunnel) != 1 {
		t.Errorf("own tenant should see its data: %+v", own)
	}
}
