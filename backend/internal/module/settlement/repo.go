package settlement

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository defines the data access interface for settlements.
// Every method is limited to tenantID.
type Repository interface {
	// FindByID loads a settlement in storeID; storeID 0 is the super_admin
	// wildcard (all stores of the tenant).
	FindByID(tenantID, id, storeID int64) (*Settlement, error)
	// FindByIDForUpdate is FindByID that also locks the row until the
	// surrounding transaction ends.
	FindByIDForUpdate(tenantID, id, storeID int64) (*Settlement, error)
	FindPayments(tenantID, settlementID int64) ([]Payment, error)
	Create(tenantID int64, s *Settlement) error
	Update(tenantID int64, s *Settlement) error
	CreateItems(tenantID int64, items []SettlementItem) error
	FindItems(tenantID, settlementID int64) ([]SettlementItem, error)
	CreatePayment(tenantID int64, p *Payment) error
	CreateReceipt(tenantID, storeID, settlementID, operatorID int64, content map[string]interface{}) error
	ListByStore(tenantID, storeID int64, status string, page, pageSize int) ([]Settlement, int64, error)
	// CustomerExists reports whether the customer belongs to the tenant.
	CustomerExists(tenantID, customerID int64) (bool, error)
	// SourceExists reports whether the row an item refers to belongs to the
	// tenant (and, for store-level sources, to storeID when it is non-zero).
	// Unknown source types report true: they reference no table.
	SourceExists(tenantID, storeID int64, sourceType string, sourceID int64) (bool, error)
}

type repo struct {
	db *gorm.DB
}

var settlementCodeSeq atomic.Uint64

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindByID(tenantID, id, storeID int64) (*Settlement, error) {
	var s Settlement
	q := r.db.Where("id = ? AND tenant_id = ?", id, tenantID)
	if storeID > 0 {
		q = q.Where("store_id = ?", storeID)
	}
	err := q.First(&s).Error
	return &s, err
}

func (r *repo) FindByIDForUpdate(tenantID, id, storeID int64) (*Settlement, error) {
	var s Settlement
	q := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND tenant_id = ?", id, tenantID)
	if storeID > 0 {
		q = q.Where("store_id = ?", storeID)
	}
	err := q.First(&s).Error
	return &s, err
}

func (r *repo) FindPayments(tenantID, settlementID int64) ([]Payment, error) {
	var payments []Payment
	err := r.db.Where("settlement_id = ? AND tenant_id = ?", settlementID, tenantID).Order("id").Find(&payments).Error
	return payments, err
}

func (r *repo) Create(tenantID int64, s *Settlement) error {
	s.TenantID = tenantID
	return r.db.Create(s).Error
}

// Update writes every column of s, limited to the tenant's row.
func (r *repo) Update(tenantID int64, s *Settlement) error {
	s.TenantID = tenantID
	return r.db.Model(s).Where("tenant_id = ?", tenantID).Select("*").Updates(s).Error
}

func (r *repo) CreateItems(tenantID int64, items []SettlementItem) error {
	for i := range items {
		items[i].TenantID = tenantID
	}
	return r.db.Create(&items).Error
}

func (r *repo) FindItems(tenantID, settlementID int64) ([]SettlementItem, error) {
	var items []SettlementItem
	err := r.db.Where("settlement_id = ? AND tenant_id = ?", settlementID, tenantID).Find(&items).Error
	return items, err
}

func (r *repo) CreatePayment(tenantID int64, p *Payment) error {
	p.TenantID = tenantID
	return r.db.Create(p).Error
}

func (r *repo) CreateReceipt(tenantID, storeID, settlementID, operatorID int64, content map[string]interface{}) error {
	data, err := json.Marshal(content)
	if err != nil {
		return err
	}
	return r.db.Table("print_jobs").Create(map[string]interface{}{
		"tenant_id":   tenantID,
		"store_id":    storeID,
		"type":        "receipt",
		"ref_type":    "settlement",
		"ref_id":      settlementID,
		"content":     json.RawMessage(data),
		"operator_id": printJobOperatorIDValue(operatorID),
		"created_at":  time.Now().UTC(),
	}).Error
}

func printJobOperatorIDValue(operatorID int64) interface{} {
	if operatorID <= 0 {
		return nil
	}
	return &operatorID
}

func (r *repo) ListByStore(tenantID, storeID int64, status string, page, pageSize int) ([]Settlement, int64, error) {
	var list []Settlement
	var total int64
	q := r.db.Where("tenant_id = ? AND store_id = ?", tenantID, storeID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	q.Model(&Settlement{}).Count(&total)
	offset := (page - 1) * pageSize
	err := q.Order("created_at DESC").Offset(offset).Limit(pageSize).Find(&list).Error
	return list, total, err
}

func (r *repo) CustomerExists(tenantID, customerID int64) (bool, error) {
	return r.exists("customers", r.db.Where("id = ? AND tenant_id = ?", customerID, tenantID))
}

func (r *repo) SourceExists(tenantID, storeID int64, sourceType string, sourceID int64) (bool, error) {
	var table string
	storeLevel := false
	switch sourceType {
	case "product":
		table = "products" // tenant-wide catalogue
	case "appointment":
		table, storeLevel = "appointments", true
	case "boarding_order":
		table, storeLevel = "boarding_orders", true
	default:
		return true, nil
	}
	q := r.db.Where("id = ? AND tenant_id = ?", sourceID, tenantID)
	if storeLevel && storeID > 0 {
		q = q.Where("store_id = ?", storeID)
	}
	return r.exists(table, q)
}

func (r *repo) exists(table string, q *gorm.DB) (bool, error) {
	var count int64
	if err := q.Table(table).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// GenerateCode creates a high-entropy settlement code with the current date
// prefix. Codes are unique per tenant (uq_settlements_tenant_code).
func GenerateCode() string {
	now := time.Now()
	seq := settlementCodeSeq.Add(1) % 1000
	return fmt.Sprintf("S%s%09d%03d", now.Format("20060102"), now.UnixNano()%1_000_000_000, seq)
}
