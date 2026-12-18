package wx

import (
	"time"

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

	// FindTenantIDByCode resolves the default tenant for development
	// requests without an AppID.
	FindTenantIDByCode(code string) (int64, error)
	ListStores(tenantID int64) ([]Store, error)
	ListPets(tenantID, customerID int64) ([]Pet, error)
	CreatePet(tenantID, customerID int64, req CreatePetRequest) (int64, error)
	ListCustomerAppointments(tenantID, customerID int64, from time.Time) ([]MyAppointment, error)
	// CountStations is how many bookings a store can serve at once.
	CountStations(tenantID, storeID int64) (int64, error)
	// CountBusy counts the store's live bookings overlapping [start, end).
	CountBusy(tenantID, storeID int64, start, end time.Time) (int64, error)

	FindCustomer(tenantID, customerID int64) (*member.Customer, error)
	ListTiers(tenantID int64) ([]member.MembershipTier, error)
	// ListLedger pages a customer's wallet or points transactions, newest
	// first. kind is "wallet" or "points".
	ListLedger(tenantID, customerID int64, kind string, limit, offset int) ([]LedgerEntry, error)
	// ListOrders pages a customer's paid and refunded settlements, newest
	// first, with their items.
	ListOrders(tenantID, customerID int64, limit, offset int) ([]Order, error)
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

func (r *repo) FindTenantIDByCode(code string) (int64, error) {
	var row struct{ ID int64 }
	err := r.db.Table("tenants").Select("id").
		Where("code = ? AND status = 1 AND deleted_at IS NULL", code).Take(&row).Error
	return row.ID, err
}

func (r *repo) ListStores(tenantID int64) ([]Store, error) {
	out := []Store{}
	err := r.db.Raw(`SELECT id, name, COALESCE(address, '') AS address, COALESCE(phone, '') AS phone
		FROM stores WHERE tenant_id = ? AND status = 1 AND deleted_at IS NULL ORDER BY id`, tenantID).Scan(&out).Error
	return out, err
}

func (r *repo) ListPets(tenantID, customerID int64) ([]Pet, error) {
	out := []Pet{}
	err := r.db.Raw(`SELECT id, name, species, COALESCE(breed, '') AS breed FROM pets
		WHERE tenant_id = ? AND customer_id = ? AND deleted_at IS NULL ORDER BY id`, tenantID, customerID).Scan(&out).Error
	return out, err
}

func (r *repo) CreatePet(tenantID, customerID int64, req CreatePetRequest) (int64, error) {
	var id int64
	err := r.db.Raw(`INSERT INTO pets (tenant_id, customer_id, name, species, breed, gender)
		VALUES (?, ?, ?, ?, NULLIF(?, ''), ?) RETURNING id`,
		tenantID, customerID, req.Name, req.Species, req.Breed, req.Gender).Scan(&id).Error
	return id, err
}

func (r *repo) ListCustomerAppointments(tenantID, customerID int64, from time.Time) ([]MyAppointment, error) {
	out := []MyAppointment{}
	err := r.db.Raw(`SELECT a.id, a.store_id, s.name AS store_name, a.status, a.scheduled_start, a.scheduled_end,
		COALESCE(p.name, '') AS pet_name,
		COALESCE((SELECT ai.service_name FROM appointment_items ai
		          WHERE ai.appointment_id = a.id AND ai.tenant_id = a.tenant_id ORDER BY ai.id LIMIT 1), '') AS service_name
		FROM appointments a
		JOIN stores s ON s.id = a.store_id AND s.tenant_id = a.tenant_id
		LEFT JOIN pets p ON p.id = a.pet_id AND p.tenant_id = a.tenant_id
		WHERE a.tenant_id = ? AND a.customer_id = ? AND a.scheduled_start >= ?
		ORDER BY a.scheduled_start`, tenantID, customerID, from).Scan(&out).Error
	return out, err
}

func (r *repo) CountStations(tenantID, storeID int64) (int64, error) {
	var n int64
	err := r.db.Raw(`SELECT count(*) FROM stations WHERE tenant_id = ? AND store_id = ? AND status = 1 AND deleted_at IS NULL`,
		tenantID, storeID).Scan(&n).Error
	return n, err
}

func (r *repo) CountBusy(tenantID, storeID int64, start, end time.Time) (int64, error) {
	var n int64
	err := r.db.Raw(`SELECT count(*) FROM appointments
		WHERE tenant_id = ? AND store_id = ? AND deleted_at IS NULL
		  AND status IN ('pending', 'arrived', 'in_progress')
		  AND scheduled_start < ? AND COALESCE(scheduled_end, scheduled_start + interval '30 minutes') > ?`,
		tenantID, storeID, end, start).Scan(&n).Error
	return n, err
}

func (r *repo) FindCustomer(tenantID, customerID int64) (*member.Customer, error) {
	var c member.Customer
	err := r.db.Where("tenant_id = ? AND id = ? AND deleted_at IS NULL", tenantID, customerID).First(&c).Error
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repo) ListTiers(tenantID int64) ([]member.MembershipTier, error) {
	var tiers []member.MembershipTier
	err := r.db.Where("tenant_id = ?", tenantID).Order("min_total_spend, sort, id").Find(&tiers).Error
	return tiers, err
}

func (r *repo) ListLedger(tenantID, customerID int64, kind string, limit, offset int) ([]LedgerEntry, error) {
	table := "wallet_transactions"
	if kind == "points" {
		table = "points_transactions"
	}
	var list []LedgerEntry
	err := r.db.Raw(`SELECT t.id, t.type, t.amount, t.balance_after, COALESCE(s.name, '') AS store_name, t.created_at
		FROM `+table+` t LEFT JOIN stores s ON s.id = t.store_id AND s.tenant_id = t.tenant_id
		WHERE t.tenant_id = ? AND t.customer_id = ?
		ORDER BY t.created_at DESC, t.id DESC LIMIT ? OFFSET ?`,
		tenantID, customerID, limit, offset).Scan(&list).Error
	return list, err
}

func (r *repo) ListOrders(tenantID, customerID int64, limit, offset int) ([]Order, error) {
	var orders []Order
	err := r.db.Raw(`SELECT st.id, st.code, st.biz_type, st.status, COALESCE(s.name, '') AS store_name,
			st.total_amount, st.discount_amount, st.paid_amount, st.paid_at,
			COALESCE((SELECT string_agg(DISTINCT p.method, ',') FROM payments p
				WHERE p.tenant_id = st.tenant_id AND p.settlement_id = st.id AND p.status IN ('success', 'refunded')), '') AS methods
		FROM settlements st LEFT JOIN stores s ON s.id = st.store_id AND s.tenant_id = st.tenant_id
		WHERE st.tenant_id = ? AND st.customer_id = ? AND st.status IN ('paid', 'refunded')
			AND st.paid_amount > 0 -- a refund's red-ink reversal is not an order of its own
		ORDER BY COALESCE(st.paid_at, st.created_at) DESC, st.id DESC LIMIT ? OFFSET ?`,
		tenantID, customerID, limit, offset).Scan(&orders).Error
	if err != nil || len(orders) == 0 {
		return orders, err
	}
	ids := make([]int64, len(orders))
	for i, o := range orders {
		ids[i] = o.ID
	}
	var items []OrderItem
	err = r.db.Raw(`SELECT settlement_id, name, quantity, amount FROM settlement_items
		WHERE tenant_id = ? AND settlement_id IN ? ORDER BY settlement_id, id`, tenantID, ids).Scan(&items).Error
	if err != nil {
		return nil, err
	}
	byID := map[int64]*Order{}
	for i := range orders {
		orders[i].Items = []OrderItem{}
		byID[orders[i].ID] = &orders[i]
	}
	for _, it := range items {
		if o := byID[it.SettlementID]; o != nil {
			o.Items = append(o.Items, it)
		}
	}
	return orders, nil
}
