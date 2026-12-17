package dashboard

import (
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/timeutil"
)

// Repository defines the data access interface for dashboard.
// Every method is limited to tenantID; storeID 0 means all stores of that tenant.
type Repository interface {
	GetRevenueToday(tenantID, storeID int64, tz string) (int64, error)
	GetAppointmentCountToday(tenantID, storeID int64, tz string) (int64, error)
	GetPetsInStore(tenantID, storeID int64, tz string) (int64, error)
	GetNewMembersToday(tenantID, storeID int64, tz string) (int64, error)
	GetRevenueTrend(tenantID, storeID int64, days int, tz string) ([]RevenuePoint, error)
	GetTodayAppointments(tenantID, storeID int64, tz string) ([]AppointmentTimelineItem, error)
	GetPopularServices(tenantID, storeID int64, month time.Time) ([]ServiceRank, error)
	GetInventoryAlerts(tenantID, storeID int64) ([]InventoryAlert, error)
	GetMemberComposition(tenantID, storeID int64) ([]TierComposition, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

// storeScope adds "<col> = storeID" unless storeID is 0 (all stores of the tenant).
func storeScope(db *gorm.DB, col string, storeID int64) *gorm.DB {
	if storeID > 0 {
		return db.Where(col+" = ?", storeID)
	}
	return db
}

func (r *repo) GetRevenueToday(tenantID, storeID int64, tz string) (int64, error) {
	start := timeutil.StartOfDay(time.Now().UTC(), tz)
	end := timeutil.EndOfDay(time.Now().UTC(), tz)
	var amount int64
	q := r.db.Table("settlements").
		Select("COALESCE(SUM(paid_amount), 0)").
		Where("tenant_id = ? AND status = 'paid' AND paid_at >= ? AND paid_at < ?", tenantID, start, end)
	err := storeScope(q, "store_id", storeID).Scan(&amount).Error
	return amount, err
}

func (r *repo) GetAppointmentCountToday(tenantID, storeID int64, tz string) (int64, error) {
	start := timeutil.StartOfDay(time.Now().UTC(), tz)
	end := timeutil.EndOfDay(time.Now().UTC(), tz)
	var count int64
	q := r.db.Table("appointments").
		Where("tenant_id = ? AND scheduled_start >= ? AND scheduled_start < ? AND deleted_at IS NULL", tenantID, start, end)
	err := storeScope(q, "store_id", storeID).Count(&count).Error
	return count, err
}

func (r *repo) GetPetsInStore(tenantID, storeID int64, tz string) (int64, error) {
	now := time.Now().UTC()
	start := timeutil.StartOfDay(now, tz)
	end := timeutil.EndOfDay(now, tz)

	// Count distinct pets across checked-in boarding orders and today's
	// arrived / in-progress appointments.
	boardingStore, apptStore := "", ""
	boardingArgs := []interface{}{tenantID}
	apptArgs := []interface{}{tenantID, start, end}
	if storeID > 0 {
		boardingStore = " AND store_id = ?"
		apptStore = " AND store_id = ?"
		boardingArgs = append(boardingArgs, storeID)
		apptArgs = append(apptArgs, storeID)
	}
	args := append(boardingArgs, apptArgs...)

	var total int64
	err := r.db.Raw(`
		SELECT COUNT(DISTINCT pet_id) FROM (
			SELECT pet_id FROM boarding_orders
			WHERE tenant_id = ? AND status = 'checked_in' AND deleted_at IS NULL`+boardingStore+`
			UNION
			SELECT pet_id FROM appointments
			WHERE tenant_id = ? AND status IN ('arrived','in_progress')
			  AND scheduled_start >= ? AND scheduled_start < ?
			  AND deleted_at IS NULL AND pet_id IS NOT NULL`+apptStore+`
		) AS pets
	`, args...).Scan(&total).Error
	return total, err
}

func (r *repo) GetNewMembersToday(tenantID, storeID int64, tz string) (int64, error) {
	start := timeutil.StartOfDay(time.Now().UTC(), tz)
	end := timeutil.EndOfDay(time.Now().UTC(), tz)
	var count int64
	q := r.db.Table("customers").
		Where("tenant_id = ? AND created_at >= ? AND created_at < ? AND deleted_at IS NULL", tenantID, start, end)
	err := storeScope(q, "register_store_id", storeID).Count(&count).Error
	return count, err
}

func (r *repo) GetRevenueTrend(tenantID, storeID int64, days int, tz string) ([]RevenuePoint, error) {
	start := timeutil.StartOfDay(time.Now().UTC().AddDate(0, 0, -days+1), tz)
	end := timeutil.EndOfDay(time.Now().UTC(), tz)

	var points []RevenuePoint
	q := r.db.Table("settlements").
		Select("to_char(paid_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD') as date, COALESCE(SUM(paid_amount), 0) as amount").
		Where("tenant_id = ? AND status = 'paid' AND paid_at >= ? AND paid_at < ?", tenantID, start, end)
	err := storeScope(q, "store_id", storeID).
		Group("to_char(paid_at AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD')").
		Order("date ASC").
		Scan(&points).Error
	return points, err
}

func (r *repo) GetTodayAppointments(tenantID, storeID int64, tz string) ([]AppointmentTimelineItem, error) {
	start := timeutil.StartOfDay(time.Now().UTC(), tz)
	end := timeutil.EndOfDay(time.Now().UTC(), tz)

	var items []AppointmentTimelineItem
	q := r.db.Table("appointments a").
		Select("a.id, COALESCE(p.name, '') as pet_name, COALESCE(cu.name, a.contact_name, '散客') as customer_name, ai.service_name, a.scheduled_start, a.scheduled_end, a.status, COALESCE(s.name, '') as station_name").
		Joins("LEFT JOIN pets p ON p.id = a.pet_id AND p.tenant_id = ?", tenantID).
		Joins("LEFT JOIN customers cu ON cu.id = a.customer_id AND cu.tenant_id = ?", tenantID).
		Joins("LEFT JOIN appointment_items ai ON ai.appointment_id = a.id AND ai.tenant_id = ?", tenantID).
		Joins("LEFT JOIN stations s ON s.id = a.station_id AND s.tenant_id = ?", tenantID).
		Where("a.tenant_id = ? AND a.scheduled_start >= ? AND a.scheduled_start < ? AND a.deleted_at IS NULL", tenantID, start, end)
	err := storeScope(q, "a.store_id", storeID).
		Order("a.scheduled_start ASC").
		Scan(&items).Error
	return items, err
}

func (r *repo) GetPopularServices(tenantID, storeID int64, month time.Time) ([]ServiceRank, error) {
	var ranks []ServiceRank
	q := r.db.Table("appointment_items ai").
		Select("ai.service_name, COUNT(*) as count").
		Joins("JOIN appointments a ON a.id = ai.appointment_id AND a.tenant_id = ?", tenantID).
		Where("ai.tenant_id = ? AND a.deleted_at IS NULL AND date_trunc('month', a.scheduled_start) = date_trunc('month', ?::timestamptz)", tenantID, month)
	err := storeScope(q, "a.store_id", storeID).
		Group("ai.service_name").
		Order("count DESC").
		Limit(10).
		Scan(&ranks).Error
	return ranks, err
}

func (r *repo) GetInventoryAlerts(tenantID, storeID int64) ([]InventoryAlert, error) {
	var alerts []InventoryAlert
	q := r.db.Table("inventory i").
		Select("i.product_id, p.name as product_name, i.quantity, i.safety_stock, COALESCE(p.unit, '') as unit").
		Joins("JOIN products p ON p.id = i.product_id AND p.tenant_id = ? AND p.deleted_at IS NULL", tenantID).
		Where("i.tenant_id = ? AND i.quantity <= i.safety_stock AND i.safety_stock > 0", tenantID)
	err := storeScope(q, "i.store_id", storeID).
		Order("(i.quantity::float / NULLIF(i.safety_stock, 0)) ASC").
		Scan(&alerts).Error
	return alerts, err
}

// GetMemberComposition counts the tenant's members per tier. Members belong to
// the tenant, not to a store, so storeID does not narrow the result (unchanged
// from the single-tenant behaviour).
func (r *repo) GetMemberComposition(tenantID, storeID int64) ([]TierComposition, error) {
	_ = storeID // members are tenant-wide
	var comps []TierComposition
	err := r.db.Table("customers c").
		Select("mt.name as tier_name, COUNT(*) as count").
		Joins("JOIN membership_tiers mt ON mt.id = c.tier_id AND mt.tenant_id = ?", tenantID).
		Where("c.tenant_id = ? AND c.deleted_at IS NULL", tenantID).
		Group("mt.name, mt.sort").
		Order("mt.sort ASC").
		Scan(&comps).Error
	return comps, err
}
