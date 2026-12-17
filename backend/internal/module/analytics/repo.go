package analytics

import (
	"time"

	"gorm.io/gorm"
)

// Repository defines the data access interface for analytics.
// Every method is limited to tenantID; storeID 0 means all stores of that tenant.
type Repository interface {
	GetRevenueTrend(tenantID, storeID int64, months int) ([]RevenueTrendPoint, error)
	GetServiceBreakdown(tenantID, storeID int64, start, end time.Time) ([]ServiceBreakdown, error)
	GetPeakHours(tenantID, storeID int64, start, end time.Time) ([]PeakHourPoint, error)
	GetRetentionFunnel(tenantID, storeID int64) ([]RetentionBucket, error)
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

func (r *repo) GetRevenueTrend(tenantID, storeID int64, months int) ([]RevenueTrendPoint, error) {
	var pts []RevenueTrendPoint
	q := r.db.Table("settlements").
		Select("to_char(paid_at, 'YYYY-MM') as month, COALESCE(SUM(paid_amount), 0) as amount").
		Where("tenant_id = ? AND status = 'paid' AND paid_at >= now() - (? || ' months')::interval", tenantID, months)
	err := storeScope(q, "store_id", storeID).
		Group("to_char(paid_at, 'YYYY-MM')").
		Order("month ASC").
		Scan(&pts).Error
	return pts, err
}

func (r *repo) GetServiceBreakdown(tenantID, storeID int64, start, end time.Time) ([]ServiceBreakdown, error) {
	var breakdown []ServiceBreakdown
	q := r.db.Table("settlement_items si").
		Select("COALESCE(sc.name, '其他') as category_name, COALESCE(SUM(si.amount), 0) as amount").
		Joins("JOIN settlements s ON s.id = si.settlement_id AND s.status = 'paid' AND s.tenant_id = ?", tenantID).
		Joins("LEFT JOIN service_offerings so ON so.id = si.source_id AND si.source_type = 'appointment' AND so.tenant_id = ?", tenantID).
		Joins("LEFT JOIN services sv ON sv.id = so.service_id AND sv.tenant_id = ?", tenantID).
		Joins("LEFT JOIN service_categories sc ON sc.id = sv.category_id AND sc.tenant_id = ?", tenantID).
		Where("si.tenant_id = ? AND s.paid_at >= ? AND s.paid_at < ?", tenantID, start, end)
	err := storeScope(q, "s.store_id", storeID).
		Group("sc.name").
		Order("amount DESC").
		Scan(&breakdown).Error
	// Calculate percentages
	var total int64
	for _, b := range breakdown {
		total += b.Amount
	}
	for i := range breakdown {
		if total > 0 {
			breakdown[i].Percentage = float64(breakdown[i].Amount) / float64(total) * 100
		}
	}
	return breakdown, err
}

func (r *repo) GetPeakHours(tenantID, storeID int64, start, end time.Time) ([]PeakHourPoint, error) {
	var pts []PeakHourPoint
	q := r.db.Table("settlements").
		Select("EXTRACT(HOUR FROM paid_at)::int as hour, COUNT(*) as count").
		Where("tenant_id = ? AND status = 'paid' AND paid_at >= ? AND paid_at < ?", tenantID, start, end)
	err := storeScope(q, "store_id", storeID).
		Group("EXTRACT(HOUR FROM paid_at)").
		Order("hour ASC").
		Scan(&pts).Error
	return pts, err
}

func (r *repo) GetRetentionFunnel(tenantID, storeID int64) ([]RetentionBucket, error) {
	storeCond := ""
	args := []interface{}{tenantID}
	if storeID > 0 {
		storeCond = " AND s.store_id = ?"
		args = append(args, storeID)
	}
	args = append(args, tenantID)

	var buckets []RetentionBucket
	err := r.db.Raw(`
		SELECT
			CASE
				WHEN visit_count = 1 THEN '1次'
				WHEN visit_count BETWEEN 2 AND 3 THEN '2-3次'
				WHEN visit_count BETWEEN 4 AND 6 THEN '4-6次'
				ELSE '7次+'
			END as bucket,
			COUNT(*) as count
		FROM (
			SELECT c.id, COUNT(s.id) as visit_count
			FROM customers c
			JOIN settlements s ON s.customer_id = c.id
				AND s.status = 'paid' AND s.tenant_id = ?`+storeCond+`
			WHERE c.tenant_id = ? AND c.deleted_at IS NULL
			GROUP BY c.id
		) sub
		GROUP BY bucket
		ORDER BY MIN(visit_count) ASC
	`, args...).Scan(&buckets).Error
	return buckets, err
}
