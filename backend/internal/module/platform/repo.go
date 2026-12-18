package platform

import (
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// Repository is the console's data access. Tenants, stores, users and
// platform_admins have no row-level security; onboarding writes the new
// tenant's business rows with the tenant set on the transaction.
type Repository interface {
	FindAdmin(username string) (*Admin, error)
	ListTenants() ([]TenantView, error)
	GetTenant(id int64) (*TenantView, error)
	SetTenantStatus(id int64, status int16) (bool, error)
	// CreateTenant creates the tenant with its first store, admin user and
	// defaults in one transaction, and returns the tenant ID.
	CreateTenant(req CreateTenantRequest, passwordHash string) (int64, error)
	// ResetPassword sets a tenant user's password and unlocks the account;
	// false when no such user is in the tenant.
	ResetPassword(tenantID int64, username, passwordHash string) (bool, error)
}

// ErrCodeTaken means a tenant with that code exists.
var ErrCodeTaken = errCodeTaken{}

type errCodeTaken struct{}

func (errCodeTaken) Error() string { return "tenant code taken" }

type repo struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repo{db: db} }

func (r *repo) FindAdmin(username string) (*Admin, error) {
	var a Admin
	err := r.db.Table("platform_admins").Select("id, username, password_hash, status").
		Where("username = ? AND status = 1", username).Take(&a).Error
	if err != nil {
		return nil, err
	}
	return &a, nil
}

const tenantViewSQL = `SELECT t.id, t.code, t.name, t.status, t.created_at,
	(SELECT count(*) FROM stores s WHERE s.tenant_id = t.id AND s.deleted_at IS NULL) AS store_count,
	(SELECT count(*) FROM users u WHERE u.tenant_id = t.id AND u.deleted_at IS NULL) AS user_count
	FROM tenants t WHERE t.deleted_at IS NULL`

func (r *repo) ListTenants() ([]TenantView, error) {
	out := []TenantView{}
	err := r.db.Raw(tenantViewSQL + ` ORDER BY t.id`).Scan(&out).Error
	return out, err
}

func (r *repo) GetTenant(id int64) (*TenantView, error) {
	var v TenantView
	err := r.db.Raw(tenantViewSQL+` AND t.id = ?`, id).Scan(&v).Error
	if err == nil && v.ID == 0 {
		err = gorm.ErrRecordNotFound
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *repo) SetTenantStatus(id int64, status int16) (bool, error) {
	res := r.db.Exec(`UPDATE tenants SET status = ?, updated_at = now() WHERE id = ? AND deleted_at IS NULL`, status, id)
	return res.RowsAffected > 0, res.Error
}

func (r *repo) ResetPassword(tenantID int64, username, passwordHash string) (bool, error) {
	res := r.db.Exec(`UPDATE users SET password_hash = ?, failed_login_count = 0, locked_until = NULL, updated_at = now()
		WHERE tenant_id = ? AND username = ? AND deleted_at IS NULL`, passwordHash, tenantID, username)
	return res.RowsAffected > 0, res.Error
}

func (r *repo) CreateTenant(req CreateTenantRequest, passwordHash string) (int64, error) {
	var tenantID int64
	err := r.db.Connection(func(held *gorm.DB) error {
		return held.Session(&gorm.Session{}).Transaction(func(tx *gorm.DB) error {
			if err := tx.Raw(`INSERT INTO tenants (code, name) VALUES (?, ?) RETURNING id`, req.Code, req.Name).Scan(&tenantID).Error; err != nil {
				if strings.Contains(err.Error(), "tenants_code_key") {
					return ErrCodeTaken
				}
				return err
			}
			// Row-level security: the new tenant's rows are written as that
			// tenant, for this transaction only.
			if err := tx.Exec(`SELECT set_config('app.tenant_id', ?, true)`, strconv.FormatInt(tenantID, 10)).Error; err != nil {
				return err
			}
			var storeID, userID int64
			if err := tx.Raw(`INSERT INTO stores (tenant_id, code, name) VALUES (?, 'MAIN', ?) RETURNING id`, tenantID, req.StoreName).Scan(&storeID).Error; err != nil {
				return err
			}
			avatar := []rune(req.AdminDisplayName)
			if err := tx.Raw(`INSERT INTO users (tenant_id, username, password_hash, display_name, avatar_text, last_store_id)
				VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, tenantID, req.AdminUsername, passwordHash, req.AdminDisplayName,
				string(avatar[:1]), storeID).Scan(&userID).Error; err != nil {
				return err
			}
			if err := tx.Exec(`INSERT INTO user_store_roles (tenant_id, user_id, store_id, role_id)
				SELECT ?, ?, ?, id FROM roles WHERE code = 'super_admin'`, tenantID, userID, storeID).Error; err != nil {
				return err
			}
			for i, t := range defaultTiers {
				if err := tx.Exec(`INSERT INTO membership_tiers (tenant_id, code, name, min_total_spend, discount_rate, points_rate, sort)
					VALUES (?, ?, ?, ?, ?, ?, ?)`, tenantID, t.code, t.name, t.minSpend, t.discountRate, t.pointsRate, i).Error; err != nil {
					return err
				}
			}
			for i, c := range defaultCategories {
				if err := tx.Exec(`INSERT INTO service_categories (tenant_id, code, name, color, sort) VALUES (?, ?, ?, ?, ?)`,
					tenantID, c.code, c.name, c.color, i).Error; err != nil {
					return err
				}
			}
			for i, rt := range defaultRoomTypes {
				if err := tx.Exec(`INSERT INTO room_types (tenant_id, store_id, code, name, price_per_night, capacity, sort)
					VALUES (?, ?, ?, ?, ?, ?, ?)`, tenantID, storeID, rt.code, rt.name, rt.price, rt.capacity, i).Error; err != nil {
					return err
				}
			}
			for _, kv := range defaultTenantSettings {
				if err := tx.Exec(`INSERT INTO system_settings (tenant_id, store_id, key, value) VALUES (?, NULL, ?, ?::jsonb)`,
					tenantID, kv[0], kv[1]).Error; err != nil {
					return err
				}
			}
			for _, kv := range defaultStoreSettings {
				if err := tx.Exec(`INSERT INTO system_settings (tenant_id, store_id, key, value) VALUES (?, ?, ?, ?::jsonb)`,
					tenantID, storeID, kv[0], kv[1]).Error; err != nil {
					return err
				}
			}
			return nil
		})
	})
	return tenantID, err
}
