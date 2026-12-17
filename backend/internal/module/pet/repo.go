package pet

import (
	"gorm.io/gorm"
)

// Repository defines the data access interface for pets. Every method is
// limited to one tenant.
type Repository interface {
	Create(tenantID int64, p *Pet) error
	FindByID(tenantID, id int64) (*Pet, error)
	Update(tenantID int64, p *Pet) error
	ListByCustomer(tenantID, customerID int64) ([]Pet, error)
	// CustomerExists reports whether a live customer with this ID belongs to the tenant.
	CustomerExists(tenantID, customerID int64) (bool, error)
	CreateHealthRecord(tenantID int64, r *HealthRecord) error
	FindHealthRecords(tenantID, petID int64) ([]HealthRecord, error)
	CreateWeightRecord(tenantID int64, r *WeightRecord) error
	FindWeightRecords(tenantID, petID int64) ([]WeightRecord, error)
	FindConsumptionRecords(tenantID, petID int64) ([]ConsumptionRecord, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) Create(tenantID int64, p *Pet) error {
	p.TenantID = tenantID
	return r.db.Create(p).Error
}

func (r *repo) FindByID(tenantID, id int64) (*Pet, error) {
	var p Pet
	err := r.db.Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", id, tenantID).First(&p).Error
	return &p, err
}

// Update saves every column of p, limited to the tenant. (Save is not used
// because it falls back to an upsert when no row matches.)
func (r *repo) Update(tenantID int64, p *Pet) error {
	p.TenantID = tenantID
	return r.db.Model(&Pet{}).Where("id = ? AND tenant_id = ?", p.ID, tenantID).
		Select("*").Omit("id", "tenant_id", "created_at").Updates(p).Error
}

func (r *repo) ListByCustomer(tenantID, customerID int64) ([]Pet, error) {
	var list []Pet
	err := r.db.Where("customer_id = ? AND tenant_id = ? AND deleted_at IS NULL", customerID, tenantID).
		Find(&list).Error
	return list, err
}

func (r *repo) CustomerExists(tenantID, customerID int64) (bool, error) {
	var n int64
	err := r.db.Table("customers").
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", customerID, tenantID).
		Count(&n).Error
	return n > 0, err
}

func (r *repo) CreateHealthRecord(tenantID int64, hr *HealthRecord) error {
	hr.TenantID = tenantID
	return r.db.Create(hr).Error
}

func (r *repo) FindHealthRecords(tenantID, petID int64) ([]HealthRecord, error) {
	var list []HealthRecord
	err := r.db.Where("pet_id = ? AND tenant_id = ?", petID, tenantID).Order("created_at DESC").Find(&list).Error
	return list, err
}

func (r *repo) CreateWeightRecord(tenantID int64, wr *WeightRecord) error {
	wr.TenantID = tenantID
	return r.db.Create(wr).Error
}

func (r *repo) FindWeightRecords(tenantID, petID int64) ([]WeightRecord, error) {
	var list []WeightRecord
	err := r.db.Where("pet_id = ? AND tenant_id = ?", petID, tenantID).Order("recorded_at ASC").Find(&list).Error
	return list, err
}

func (r *repo) FindConsumptionRecords(tenantID, petID int64) ([]ConsumptionRecord, error) {
	var list []ConsumptionRecord
	err := r.db.Raw(`
		SELECT * FROM (
			SELECT
				'appointment' AS type,
				a.id AS source_id,
				a.scheduled_start AS occurred_at,
				COALESCE(NULLIF(ai.service_name, ''), '预约服务') AS title,
				COALESCE(a.total_amount, 0) AS amount,
				a.status AS status
			FROM appointments a
			LEFT JOIN LATERAL (
				SELECT service_name
				FROM appointment_items
				WHERE appointment_id = a.id AND tenant_id = @tenant
				ORDER BY id ASC
				LIMIT 1
			) ai ON true
			WHERE a.pet_id = @pet AND a.tenant_id = @tenant AND a.deleted_at IS NULL

			UNION ALL

			SELECT
				'boarding' AS type,
				b.id AS source_id,
				COALESCE(b.actual_check_out, b.actual_check_in, b.planned_check_out, b.planned_check_in) AS occurred_at,
				'寄养服务' AS title,
				COALESCE(b.total_amount, 0) AS amount,
				b.status AS status
			FROM boarding_orders b
			WHERE b.pet_id = @pet AND b.tenant_id = @tenant AND b.deleted_at IS NULL

			UNION ALL

			SELECT
				'settlement' AS type,
				s.id AS source_id,
				COALESCE(s.paid_at, s.created_at) AS occurred_at,
				COALESCE(NULLIF(si.name, ''), s.code, '结算单') AS title,
				COALESCE(s.paid_amount, s.total_amount, 0) AS amount,
				s.status AS status
			FROM settlements s
			JOIN settlement_items si ON si.settlement_id = s.id AND si.tenant_id = @tenant
			LEFT JOIN appointments a ON si.source_type = 'appointment' AND si.source_id = a.id
				AND a.tenant_id = @tenant
			LEFT JOIN boarding_orders b ON si.source_type IN ('boarding_order', 'boarding') AND si.source_id = b.id
				AND b.tenant_id = @tenant
			WHERE s.tenant_id = @tenant AND (a.pet_id = @pet OR b.pet_id = @pet)
		) rows
		ORDER BY occurred_at DESC, source_id DESC
	`, map[string]interface{}{"tenant": tenantID, "pet": petID}).Scan(&list).Error
	return list, err
}
