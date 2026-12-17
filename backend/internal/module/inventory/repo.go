package inventory

import (
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines the data access interface for inventory.
// Every method is limited to tenantID.
type Repository interface {
	GetInventory(tenantID, storeID, productID int64) (*InventoryItem, error)
	GetInventoryForUpdate(tenantID, storeID, productID int64) (*InventoryItem, error)
	UpdateInventory(tenantID int64, inv *InventoryItem) error
	CreateTransaction(tenantID int64, tx *StockTransaction) error
	CheckSafetyStock(tenantID, storeID int64) ([]InventoryAlert, error)
	WithTx(fn func(Repository) error) error
	// ListStock returns the store's stocked products with name and price.
	ListStock(tenantID, storeID int64) ([]ProductStock, error)
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) ListStock(tenantID, storeID int64) ([]ProductStock, error) {
	var list []ProductStock
	err := r.db.Table("inventory i").
		Select("p.id AS product_id, p.name, COALESCE(p.sku, '') AS sku, COALESCE(p.unit, '') AS unit, COALESCE(p.spec, '') AS spec, p.price, i.quantity, i.safety_stock").
		Joins("JOIN products p ON p.id = i.product_id AND p.tenant_id = ? AND p.deleted_at IS NULL AND p.status = 1", tenantID).
		Where("i.tenant_id = ? AND i.store_id = ?", tenantID, storeID).
		Order("p.name").
		Scan(&list).Error
	return list, err
}

func (r *repo) GetInventory(tenantID, storeID, productID int64) (*InventoryItem, error) {
	var inv InventoryItem
	err := r.db.Where("tenant_id = ? AND store_id = ? AND product_id = ?", tenantID, storeID, productID).First(&inv).Error
	return &inv, err
}

func (r *repo) GetInventoryForUpdate(tenantID, storeID, productID int64) (*InventoryItem, error) {
	var inv InventoryItem
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("tenant_id = ? AND store_id = ? AND product_id = ?", tenantID, storeID, productID).
		First(&inv).Error
	return &inv, err
}

func (r *repo) UpdateInventory(tenantID int64, inv *InventoryItem) error {
	return r.db.Model(&InventoryItem{}).Where("id = ? AND tenant_id = ?", inv.ID, tenantID).Update("quantity", inv.Quantity).Error
}

func (r *repo) CreateTransaction(tenantID int64, tx *StockTransaction) error {
	tx.TenantID = tenantID
	return r.db.Create(tx).Error
}

func (r *repo) CheckSafetyStock(tenantID, storeID int64) ([]InventoryAlert, error) {
	var alerts []InventoryAlert
	err := r.db.Table("inventory i").
		Select("i.product_id, p.name as product_name, i.quantity, i.safety_stock").
		Joins("JOIN products p ON p.id = i.product_id AND p.tenant_id = ? AND p.deleted_at IS NULL", tenantID).
		Where("i.tenant_id = ? AND i.store_id = ? AND i.quantity <= i.safety_stock AND i.safety_stock > 0", tenantID, storeID).
		Scan(&alerts).Error
	return alerts, err
}

func (r *repo) WithTx(fn func(Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(&repo{db: tx})
	})
}
