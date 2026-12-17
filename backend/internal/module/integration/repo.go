package integration

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository is the data access for tenant_integrations.
type Repository interface {
	List(tenantID int64) ([]Integration, error)
	Get(tenantID int64, kind string) (*Integration, error)
	Upsert(i *Integration) error
	// FindTenantByAppID returns the active tenant that registered appID
	// for kind.
	FindTenantByAppID(kind, appID string) (int64, error)
	FindTenantIDByCode(code string) (int64, error)
}

type repo struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repo{db: db} }

func (r *repo) List(tenantID int64) ([]Integration, error) {
	var out []Integration
	err := r.db.Where("tenant_id = ?", tenantID).Find(&out).Error
	return out, err
}

func (r *repo) Get(tenantID int64, kind string) (*Integration, error) {
	var i Integration
	err := r.db.Where("tenant_id = ? AND kind = ?", tenantID, kind).First(&i).Error
	if err != nil {
		return nil, err
	}
	return &i, nil
}

func (r *repo) Upsert(i *Integration) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "tenant_id"}, {Name: "kind"}},
		DoUpdates: clause.AssignmentColumns([]string{"app_id", "secret_enc", "extra", "updated_at"}),
	}).Create(i).Error
}

func (r *repo) FindTenantByAppID(kind, appID string) (int64, error) {
	var row struct{ TenantID int64 }
	err := r.db.Table("tenant_integrations ti").Select("ti.tenant_id").
		Joins("JOIN tenants t ON t.id = ti.tenant_id AND t.status = 1 AND t.deleted_at IS NULL").
		Where("ti.kind = ? AND ti.app_id = ?", kind, appID).
		Take(&row).Error
	return row.TenantID, err
}

func (r *repo) FindTenantIDByCode(code string) (int64, error) {
	var row struct{ ID int64 }
	err := r.db.Table("tenants").Select("id").Where("code = ? AND deleted_at IS NULL", code).Take(&row).Error
	return row.ID, err
}
