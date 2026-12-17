package dashboard

import (
	"testing"
	"time"
)

// mockRepo implements Repository for testing
type mockRepo struct {
	revenueToday      int64
	appointmentCount  int64
	petsInStore       int64
	newMembersCount   int64
	revenueTrend      []RevenuePoint
	todayAppointments []AppointmentTimelineItem
	popularServices   []ServiceRank
	inventoryAlerts   []InventoryAlert
	memberComposition []TierComposition
	summaryErr        error

	// tenantID, when non-zero, is the only tenant whose data this fake holds;
	// queries for any other tenant see an empty database.
	tenantID   int64
	seenTenant []int64
}

// visible records the tenant the service asked for and reports whether the
// fake's data belongs to it.
func (m *mockRepo) visible(tenantID int64) bool {
	m.seenTenant = append(m.seenTenant, tenantID)
	return m.tenantID == 0 || m.tenantID == tenantID
}

func (m *mockRepo) GetRevenueToday(tenantID, storeID int64, tz string) (int64, error) {
	if !m.visible(tenantID) {
		return 0, m.summaryErr
	}
	return m.revenueToday, m.summaryErr
}
func (m *mockRepo) GetAppointmentCountToday(tenantID, storeID int64, tz string) (int64, error) {
	if !m.visible(tenantID) {
		return 0, m.summaryErr
	}
	return m.appointmentCount, m.summaryErr
}
func (m *mockRepo) GetPetsInStore(tenantID, storeID int64, tz string) (int64, error) {
	if !m.visible(tenantID) {
		return 0, m.summaryErr
	}
	return m.petsInStore, m.summaryErr
}
func (m *mockRepo) GetNewMembersToday(tenantID, storeID int64, tz string) (int64, error) {
	if !m.visible(tenantID) {
		return 0, m.summaryErr
	}
	return m.newMembersCount, m.summaryErr
}
func (m *mockRepo) GetRevenueTrend(tenantID, storeID int64, days int, tz string) ([]RevenuePoint, error) {
	if !m.visible(tenantID) {
		return nil, m.summaryErr
	}
	return m.revenueTrend, m.summaryErr
}
func (m *mockRepo) GetTodayAppointments(tenantID, storeID int64, tz string) ([]AppointmentTimelineItem, error) {
	if !m.visible(tenantID) {
		return nil, m.summaryErr
	}
	return m.todayAppointments, m.summaryErr
}
func (m *mockRepo) GetPopularServices(tenantID, storeID int64, month time.Time) ([]ServiceRank, error) {
	if !m.visible(tenantID) {
		return nil, m.summaryErr
	}
	return m.popularServices, m.summaryErr
}
func (m *mockRepo) GetInventoryAlerts(tenantID, storeID int64) ([]InventoryAlert, error) {
	if !m.visible(tenantID) {
		return nil, m.summaryErr
	}
	return m.inventoryAlerts, m.summaryErr
}
func (m *mockRepo) GetMemberComposition(tenantID, storeID int64) ([]TierComposition, error) {
	if !m.visible(tenantID) {
		return nil, m.summaryErr
	}
	return m.memberComposition, m.summaryErr
}

func TestGetSummary(t *testing.T) {
	repo := &mockRepo{
		revenueToday:     100000,
		appointmentCount: 8,
		petsInStore:      12,
		newMembersCount:  3,
		revenueTrend: []RevenuePoint{
			{Date: "2026-05-20", Amount: 50000},
			{Date: "2026-05-21", Amount: 80000},
		},
		todayAppointments: []AppointmentTimelineItem{
			{ID: 1, PetName: "布丁", ServiceName: "全套SPA", ScheduledStart: time.Now(), Status: "in_progress"},
		},
		popularServices: []ServiceRank{
			{ServiceName: "全套SPA·小型犬", Count: 15},
		},
		inventoryAlerts: []InventoryAlert{
			{ProductName: "皇家幼犬粮 2kg", Quantity: 6, SafetyStock: 8},
		},
		memberComposition: []TierComposition{
			{TierName: "普通会员", Count: 50},
			{TierName: "银卡会员", Count: 20},
		},
	}

	svc := NewService(repo, "Asia/Shanghai")
	summary, err := svc.GetSummary(1, 1)
	if err != nil {
		t.Fatalf("GetSummary() error: %v", err)
	}

	if summary.RevenueToday != 100000 {
		t.Errorf("RevenueToday = %d, want 100000", summary.RevenueToday)
	}
	if summary.AppointmentCount != 8 {
		t.Errorf("AppointmentCount = %d, want 8", summary.AppointmentCount)
	}
	if summary.PetsInStore != 12 {
		t.Errorf("PetsInStore = %d, want 12", summary.PetsInStore)
	}
	if summary.NewMembersCount != 3 {
		t.Errorf("NewMembersCount = %d, want 3", summary.NewMembersCount)
	}
	if len(summary.RevenueTrend) != 2 {
		t.Errorf("RevenueTrend length = %d, want 2", len(summary.RevenueTrend))
	}
	if len(summary.TodayAppointments) != 1 {
		t.Errorf("TodayAppointments length = %d, want 1", len(summary.TodayAppointments))
	}
	if len(summary.PopularServices) != 1 {
		t.Errorf("PopularServices length = %d, want 1", len(summary.PopularServices))
	}
	if len(summary.InventoryAlerts) != 1 {
		t.Errorf("InventoryAlerts length = %d, want 1", len(summary.InventoryAlerts))
	}
	if len(summary.MemberComposition) != 2 {
		t.Errorf("MemberComposition length = %d, want 2", len(summary.MemberComposition))
	}
}

func TestGetSummaryRequiresStoreID(t *testing.T) {
	repo := &mockRepo{}
	svc := NewService(repo, "Asia/Shanghai")
	_, err := svc.GetSummary(1, 0)
	if err == nil {
		t.Fatal("expected error for storeID=0")
	}
}

func TestGetSummaryRequiresTenantID(t *testing.T) {
	svc := NewService(&mockRepo{}, "Asia/Shanghai")
	if _, err := svc.GetSummary(0, 1); err == nil {
		t.Fatal("expected error for tenantID=0")
	}
}

func TestGetSummaryPassesTenantToEveryQuery(t *testing.T) {
	repo := &mockRepo{}
	svc := NewService(repo, "Asia/Shanghai")
	if _, err := svc.GetSummary(7, 1); err != nil {
		t.Fatalf("GetSummary() error: %v", err)
	}
	if len(repo.seenTenant) != 9 {
		t.Fatalf("repository called %d times, want 9", len(repo.seenTenant))
	}
	for i, id := range repo.seenTenant {
		if id != 7 {
			t.Errorf("call %d got tenantID %d, want 7", i, id)
		}
	}
}

func TestGetSummaryHidesOtherTenantsData(t *testing.T) {
	repo := &mockRepo{
		tenantID:          1,
		revenueToday:      100000,
		appointmentCount:  8,
		petsInStore:       12,
		newMembersCount:   3,
		revenueTrend:      []RevenuePoint{{Date: "2026-05-20", Amount: 50000}},
		popularServices:   []ServiceRank{{ServiceName: "全套SPA", Count: 15}},
		inventoryAlerts:   []InventoryAlert{{ProductName: "幼犬粮", Quantity: 6, SafetyStock: 8}},
		memberComposition: []TierComposition{{TierName: "普通会员", Count: 50}},
	}
	svc := NewService(repo, "Asia/Shanghai")
	summary, err := svc.GetSummary(2, 1)
	if err != nil {
		t.Fatalf("GetSummary() error: %v", err)
	}
	if summary.RevenueToday != 0 || summary.AppointmentCount != 0 || summary.PetsInStore != 0 || summary.NewMembersCount != 0 {
		t.Errorf("other tenant's counters leaked: %+v", summary)
	}
	if len(summary.RevenueTrend) != 0 || len(summary.PopularServices) != 0 ||
		len(summary.InventoryAlerts) != 0 || len(summary.MemberComposition) != 0 {
		t.Errorf("other tenant's lists leaked: %+v", summary)
	}
}
