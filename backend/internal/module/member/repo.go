package member

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines the data access interface for members. Every method is
// limited to one tenant.
type Repository interface {
	FindCustomerByID(tenantID, id int64) (*Customer, error)
	// FindCustomerForUpdate loads a customer and locks the row until the
	// surrounding transaction ends. Call it inside WithTx.
	FindCustomerForUpdate(tenantID, id int64) (*Customer, error)
	// WithTx runs fn in a transaction (a savepoint when already in one).
	WithTx(fn func(Repository) error) error
	UpdateCustomer(tenantID int64, c *Customer) error
	CreateWalletTx(tenantID int64, tx *WalletTransaction) error
	CreatePointsTx(tenantID int64, tx *PointsTransaction) error
	GetTiers(tenantID int64) ([]MembershipTier, error)
	ListCustomers(tenantID, storeID int64, keyword string, page, pageSize int) ([]Customer, int64, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindCustomerByID(tenantID, id int64) (*Customer, error) {
	var c Customer
	err := r.db.Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", id, tenantID).First(&c).Error
	return &c, err
}

func (r *repo) FindCustomerForUpdate(tenantID, id int64) (*Customer, error) {
	var c Customer
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND tenant_id = ? AND deleted_at IS NULL", id, tenantID).First(&c).Error
	return &c, err
}

func (r *repo) WithTx(fn func(Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(&repo{db: tx})
	})
}

func (r *repo) UpdateCustomer(tenantID int64, c *Customer) error {
	return r.db.Model(&Customer{}).Where("id = ? AND tenant_id = ?", c.ID, tenantID).
		Updates(customerUpdateFields(c)).Error
}

func customerUpdateFields(c *Customer) map[string]interface{} {
	fields := map[string]interface{}{
		"name":              c.Name,
		"phone":             c.Phone,
		"gender":            c.Gender,
		"tier_id":           c.TierID,
		"wallet_balance":    c.WalletBalance,
		"points_balance":    c.PointsBalance,
		"total_spend":       c.TotalSpend,
		"source":            c.Source,
		"register_store_id": c.RegisterStoreID,
		"last_visit_at":     c.LastVisitAt,
		"note":              c.Note,
	}
	if c.WechatOpenID != "" {
		fields["wechat_openid"] = c.WechatOpenID
	}
	return fields
}

func (r *repo) CreateWalletTx(tenantID int64, tx *WalletTransaction) error {
	tx.TenantID = tenantID
	return r.db.Create(tx).Error
}

func (r *repo) CreatePointsTx(tenantID int64, tx *PointsTransaction) error {
	tx.TenantID = tenantID
	return r.db.Create(tx).Error
}

func (r *repo) GetTiers(tenantID int64) ([]MembershipTier, error) {
	var tiers []MembershipTier
	err := r.db.Where("tenant_id = ?", tenantID).Order("sort ASC").Find(&tiers).Error
	return tiers, err
}

func (r *repo) ListCustomers(tenantID, storeID int64, keyword string, page, pageSize int) ([]Customer, int64, error) {
	var list []Customer
	var total int64
	q := r.db.Where("tenant_id = ? AND deleted_at IS NULL", tenantID)
	if keyword != "" {
		q = q.Where("name ILIKE ? OR phone ILIKE ?", "%"+keyword+"%", "%"+keyword+"%")
	}
	_ = storeID // customers are shared by every store of the tenant
	q.Model(&Customer{}).Count(&total)
	offset := (page - 1) * pageSize
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&list).Error
	return list, total, err
}
