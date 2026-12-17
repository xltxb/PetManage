package wx

import (
	"gorm.io/gorm"

	"pawprint/backend/internal/module/member"
)

// Repository is the mini-program's data access. Every method is limited to
// one tenant (merchant).
type Repository interface {
	// FindStoreTenant returns the tenant of an open store.
	FindStoreTenant(storeID int64) (int64, error)
	FindCustomerByOpenID(tenantID int64, openID string) (*member.Customer, error)
	// FindEntryTier returns the tenant's lowest membership tier, which a new
	// customer starts in.
	FindEntryTier(tenantID int64) (int64, error)
	CreateCustomer(c *member.Customer) error
	ListBookableOfferings(tenantID, storeID int64) ([]ServiceOffering, error)
	FindOffering(tenantID, id, storeID int64) (*ServiceOffering, error)
	FindPetOwnerID(tenantID, petID int64) (int64, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindStoreTenant(storeID int64) (int64, error) {
	var store struct{ TenantID int64 }
	err := r.db.Table("stores").Select("tenant_id").
		Where("id = ? AND status = 1 AND deleted_at IS NULL", storeID).
		Take(&store).Error
	return store.TenantID, err
}

func (r *repo) FindCustomerByOpenID(tenantID int64, openID string) (*member.Customer, error) {
	var c member.Customer
	err := r.db.Where("tenant_id = ? AND wechat_openid = ? AND deleted_at IS NULL", tenantID, openID).First(&c).Error
	return &c, err
}

func (r *repo) FindEntryTier(tenantID int64) (int64, error) {
	var tier struct{ ID int64 }
	err := r.db.Table("membership_tiers").Select("id").
		Where("tenant_id = ?", tenantID).
		Order("min_total_spend ASC, sort ASC, id ASC").
		Take(&tier).Error
	return tier.ID, err
}

func (r *repo) CreateCustomer(c *member.Customer) error {
	return r.db.Create(c).Error
}

func (r *repo) ListBookableOfferings(tenantID, storeID int64) ([]ServiceOffering, error) {
	var offerings []ServiceOffering
	err := r.db.Table("service_offerings so").
		Select("so.id, s.name, so.price, so.duration_min").
		Joins("JOIN services s ON s.id = so.service_id AND s.tenant_id = so.tenant_id AND s.deleted_at IS NULL").
		Where("so.tenant_id = ? AND so.store_id = ? AND so.bookable_online = true AND so.status = 1", tenantID, storeID).
		Order("so.id ASC").
		Scan(&offerings).Error
	return offerings, err
}

func (r *repo) FindOffering(tenantID, id, storeID int64) (*ServiceOffering, error) {
	var offering ServiceOffering
	err := r.db.Table("service_offerings so").
		Select("so.id, s.name, so.price, so.duration_min").
		Joins("JOIN services s ON s.id = so.service_id AND s.tenant_id = so.tenant_id AND s.deleted_at IS NULL").
		Where("so.tenant_id = ? AND so.id = ? AND so.store_id = ? AND so.bookable_online = true AND so.status = 1", tenantID, id, storeID).
		First(&offering).Error
	return &offering, err
}

func (r *repo) FindPetOwnerID(tenantID, petID int64) (int64, error) {
	var owner struct{ CustomerID int64 }
	err := r.db.Table("pets").Select("customer_id").
		Where("tenant_id = ? AND id = ? AND deleted_at IS NULL", tenantID, petID).
		Take(&owner).Error
	return owner.CustomerID, err
}
