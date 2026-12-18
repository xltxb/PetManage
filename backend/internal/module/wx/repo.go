package wx

import (
	"errors"
	"fmt"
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
	SetUnionID(tenantID, customerID int64, unionID string) error
	// AddSubscriptions records one more subscribe-message grant for each
	// notification code (capped).
	AddSubscriptions(tenantID, customerID int64, codes []string) error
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

	FindCustomerByPhone(tenantID int64, phone string) (*member.Customer, error)
	// SetPhone gives the customer a verified phone. ErrPhoneTaken when
	// another customer took it meanwhile.
	SetPhone(tenantID, customerID int64, phone string) error
	// MergeCustomer moves everything of customer from (a mini-program
	// account) to customer into (a member registered in store), adds up
	// their balances, binds into to from's openid and retires from.
	MergeCustomer(tenantID, fromID, intoID int64) error

	// ListMessages pages the customer's notifications of the given template
	// codes, newest first, one per event (an event sent on several channels
	// is listed once).
	ListMessages(tenantID, customerID int64, codes []string, limit, offset int) ([]messageRow, error)
	CountUnreadMessages(tenantID, customerID int64, codes []string) (int64, error)
	MarkMessagesRead(tenantID, customerID int64, codes []string) error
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
	err := r.db.Raw(`SELECT t.id, CASE WHEN t.ref_type = 'customer_merge' THEN 'merge' ELSE t.type END AS type, t.amount, t.balance_after, COALESCE(s.name, '') AS store_name, t.created_at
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

// ErrPhoneTaken: another customer of the tenant has the phone.
var ErrPhoneTaken = errors.New("phone taken")

// ErrAlreadyBound: the member to merge into is bound to another WeChat user.
var ErrAlreadyBound = errors.New("member bound to another openid")

func (r *repo) FindCustomerByPhone(tenantID int64, phone string) (*member.Customer, error) {
	var c member.Customer
	err := r.db.Where("tenant_id = ? AND phone = ? AND deleted_at IS NULL", tenantID, phone).First(&c).Error
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *repo) SetPhone(tenantID, customerID int64, phone string) error {
	err := r.db.Exec(`UPDATE customers SET phone = ?, updated_at = now() WHERE tenant_id = ? AND id = ?`,
		phone, tenantID, customerID).Error
	if isUniqueViolation(err) {
		return ErrPhoneTaken
	}
	return err
}

// customerTables are the tables that belong to a customer.
var customerTables = []string{
	"pets", "appointments", "boarding_orders", "settlements",
	"wallet_transactions", "points_transactions", "notification_logs",
}

func (r *repo) MergeCustomer(tenantID, fromID, intoID int64) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		// Lock both in id order, as every other customer update would.
		var rows []member.Customer
		if err := tx.Raw(`SELECT * FROM customers WHERE tenant_id = ? AND id IN (?, ?) AND deleted_at IS NULL
			ORDER BY id FOR UPDATE`, tenantID, fromID, intoID).Scan(&rows).Error; err != nil {
			return err
		}
		var from, into *member.Customer
		for i := range rows {
			switch rows[i].ID {
			case fromID:
				from = &rows[i]
			case intoID:
				into = &rows[i]
			}
		}
		if from == nil || into == nil {
			return gorm.ErrRecordNotFound
		}
		if into.WechatOpenID != "" && into.WechatOpenID != from.WechatOpenID {
			return ErrAlreadyBound
		}

		for _, t := range customerTables {
			if err := tx.Exec(`UPDATE `+t+` SET customer_id = ? WHERE tenant_id = ? AND customer_id = ?`,
				intoID, tenantID, fromID).Error; err != nil {
				return fmt.Errorf("move %s: %w", t, err)
			}
		}
		// Retire the mini-program account first: it holds the openid.
		if err := tx.Exec(`UPDATE customers SET wechat_openid = NULL, wechat_unionid = NULL, phone = ?, wallet_balance = 0,
				points_balance = 0, total_spend = 0, deleted_at = now(), updated_at = now(),
				note = TRIM(COALESCE(note, '') || ?)
			WHERE tenant_id = ? AND id = ?`,
			fmt.Sprintf("merged%d", fromID), fmt.Sprintf(" 已并入会员 #%d", intoID), tenantID, fromID).Error; err != nil {
			return err
		}

		wallet := into.WalletBalance + from.WalletBalance
		points := into.PointsBalance + from.PointsBalance
		spend := into.TotalSpend + from.TotalSpend
		// The best tier of the two, or the one the summed spend reaches.
		var tierID int64
		if err := tx.Raw(`SELECT id FROM membership_tiers WHERE tenant_id = ?
				AND (id IN (?, ?) OR min_total_spend <= ?)
			ORDER BY min_total_spend DESC, sort DESC, id DESC LIMIT 1`,
			tenantID, into.TierID, from.TierID, spend).Scan(&tierID).Error; err != nil {
			return err
		}
		if tierID == 0 {
			tierID = into.TierID
		}
		unionID := into.WechatUnionID
		if from.WechatUnionID != "" {
			unionID = from.WechatUnionID
		}
		if err := tx.Exec(`UPDATE customers SET wechat_openid = ?, wechat_unionid = NULLIF(?, ''), wallet_balance = ?,
				points_balance = ?, total_spend = ?, tier_id = ?, last_visit_at = GREATEST(last_visit_at, ?), updated_at = now()
			WHERE tenant_id = ? AND id = ?`,
			from.WechatOpenID, unionID, wallet, points, spend, tierID, from.LastVisitAt, tenantID, intoID).Error; err != nil {
			return err
		}

		// A history line so the latest balance in each ledger is the merged one.
		store := into.RegisterStoreID
		if store == nil {
			store = from.RegisterStoreID
		}
		if store != nil {
			if from.WalletBalance != 0 {
				if err := tx.Exec(`INSERT INTO wallet_transactions (tenant_id, customer_id, store_id, type, amount,
						balance_after, ref_type, ref_id, remark)
					VALUES (?, ?, ?, 'adjust', 0, ?, 'customer_merge', ?, '合并小程序账户')`,
					tenantID, intoID, *store, wallet, fromID).Error; err != nil {
					return err
				}
			}
			if from.PointsBalance != 0 {
				if err := tx.Exec(`INSERT INTO points_transactions (tenant_id, customer_id, store_id, type, amount,
						balance_after, ref_type, ref_id, remark)
					VALUES (?, ?, ?, 'adjust', 0, ?, 'customer_merge', ?, '合并小程序账户')`,
					tenantID, intoID, *store, points, fromID).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// isUniqueViolation reports a PostgreSQL unique_violation (23505).
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var coded interface{ SQLState() string }
	if errors.As(err, &coded) {
		return coded.SQLState() == "23505"
	}
	return errors.Is(err, gorm.ErrDuplicatedKey)
}

// messageEvents picks one log per event: the same template and payload
// within a minute, preferring the in-app copy.
const messageEvents = `SELECT DISTINCT ON (l.template_code, l.payload::text, date_trunc('minute', l.created_at)) l.*
	FROM notification_logs l
	WHERE l.tenant_id = ? AND l.customer_id = ? AND l.template_code IN ?
	ORDER BY l.template_code, l.payload::text, date_trunc('minute', l.created_at),
		CASE l.channel WHEN 'inapp' THEN 0 WHEN 'wechat_mp' THEN 1 ELSE 2 END, l.id`

func (r *repo) ListMessages(tenantID, customerID int64, codes []string, limit, offset int) ([]messageRow, error) {
	var rows []messageRow
	err := r.db.Raw(`WITH m AS (`+messageEvents+`)
		SELECT m.id, m.template_code, COALESCE(m.payload::text, '{}') AS payload, m.created_at, m.read_at,
			COALESCE(t.title, '') AS title, COALESCE(t.content, '') AS content,
			a.id AS appointment_id, a.scheduled_start,
			COALESCE(s.name, '') AS store_name, COALESCE(p.name, '') AS pet_name,
			COALESCE((SELECT string_agg(ai.service_name, '、' ORDER BY ai.id) FROM appointment_items ai
				WHERE ai.tenant_id = a.tenant_id AND ai.appointment_id = a.id), '') AS service_name
		FROM m
		LEFT JOIN LATERAL (SELECT nt.title, nt.content FROM notification_templates nt
			WHERE nt.code = m.template_code AND nt.channel = m.channel AND nt.status = 1
				AND (nt.tenant_id = m.tenant_id OR nt.tenant_id IS NULL)
			ORDER BY nt.tenant_id NULLS LAST LIMIT 1) t ON true
		LEFT JOIN appointments a ON a.tenant_id = m.tenant_id AND a.customer_id = m.customer_id
			AND a.id = CASE WHEN m.payload->>'appointment_id' ~ '^[0-9]{1,18}$'
				THEN (m.payload->>'appointment_id')::bigint END
		LEFT JOIN stores s ON s.tenant_id = m.tenant_id AND s.id = COALESCE(a.store_id, m.store_id)
		LEFT JOIN pets p ON p.tenant_id = m.tenant_id AND p.id = a.pet_id
		ORDER BY m.created_at DESC, m.id DESC LIMIT ? OFFSET ?`,
		tenantID, customerID, codes, limit, offset).Scan(&rows).Error
	return rows, err
}

func (r *repo) CountUnreadMessages(tenantID, customerID int64, codes []string) (int64, error) {
	var n int64
	err := r.db.Raw(`SELECT count(*) FROM (`+messageEvents+`) m WHERE m.read_at IS NULL`,
		tenantID, customerID, codes).Scan(&n).Error
	return n, err
}

func (r *repo) MarkMessagesRead(tenantID, customerID int64, codes []string) error {
	return r.db.Exec(`UPDATE notification_logs SET read_at = now()
		WHERE tenant_id = ? AND customer_id = ? AND template_code IN ? AND read_at IS NULL`,
		tenantID, customerID, codes).Error
}

func (r *repo) SetUnionID(tenantID, customerID int64, unionID string) error {
	return r.db.Exec(`UPDATE customers SET wechat_unionid = ?, updated_at = now() WHERE tenant_id = ? AND id = ?`,
		unionID, tenantID, customerID).Error
}

// maxGrants caps the stored subscribe grants per kind.
const maxGrants = 20

func (r *repo) AddSubscriptions(tenantID, customerID int64, codes []string) error {
	for _, code := range codes {
		if err := r.db.Exec(`INSERT INTO wx_subscriptions (tenant_id, customer_id, template_code, remaining)
			VALUES (?, ?, ?, 1)
			ON CONFLICT (tenant_id, customer_id, template_code)
			DO UPDATE SET remaining = LEAST(wx_subscriptions.remaining + 1, ?), updated_at = now()`,
			tenantID, customerID, code, maxGrants).Error; err != nil {
			return err
		}
	}
	return nil
}
