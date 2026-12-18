package org

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"pawprint/backend/internal/pkg/tenantdefaults"
)

var (
	errStoreCodeTaken = errors.New("store code taken")
	errUsernameTaken  = errors.New("username taken")
	errPhoneTaken     = errors.New("phone taken")
)

// Repository is the data access; every method is limited to one tenant.
type Repository interface {
	ListStores(tenantID int64) ([]StoreView, error)
	CreateStore(tenantID int64, req StoreRequest) (int64, error)
	UpdateStore(tenantID, id int64, req StoreRequest) (bool, error)

	ListStaff(tenantID int64) ([]StaffView, error)
	CreateStaff(tenantID int64, req CreateStaffRequest, passwordHash string) (int64, error)
	UpdateStaff(tenantID, id int64, req UpdateStaffRequest) (bool, error)
	// ReplaceRoles replaces the user's roles: all of them, or with
	// onlyStore > 0 only the role in that store.
	ReplaceRoles(tenantID, userID, onlyStore int64, roles []RoleAssignment) error
	SetPassword(tenantID, userID int64, passwordHash string) (bool, error)
}

type repo struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repo{db: db} }

func nullable(s string) interface{} {
	if s == "" {
		return nil
	}
	return s
}

func uniqueViolation(err error, constraint string) bool {
	return err != nil && strings.Contains(err.Error(), constraint)
}

func (r *repo) ListStores(tenantID int64) ([]StoreView, error) {
	out := []StoreView{}
	err := r.db.Raw(`SELECT s.id, s.code, s.name, COALESCE(s.phone, '') AS phone, COALESCE(s.address, '') AS address,
		s.status, s.created_at,
		(SELECT count(DISTINCT usr.user_id) FROM user_store_roles usr JOIN users u ON u.id = usr.user_id
		 WHERE usr.store_id = s.id AND usr.tenant_id = s.tenant_id AND u.deleted_at IS NULL) AS staff_count
		FROM stores s WHERE s.tenant_id = ? AND s.deleted_at IS NULL ORDER BY s.id`, tenantID).Scan(&out).Error
	return out, err
}

func (r *repo) CreateStore(tenantID int64, req StoreRequest) (int64, error) {
	var storeID int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`INSERT INTO stores (tenant_id, code, name, phone, address) VALUES (?, ?, ?, ?, ?) RETURNING id`,
			tenantID, req.Code, req.Name, nullable(req.Phone), nullable(req.Address)).Scan(&storeID).Error; err != nil {
			if uniqueViolation(err, "uq_stores_tenant_code") {
				return errStoreCodeTaken
			}
			return err
		}
		if err := tenantdefaults.InsertStoreDefaults(tx, tenantID, storeID); err != nil {
			return err
		}
		// Every 商户管理员 of the tenant also manages the new store.
		return tx.Exec(`INSERT INTO user_store_roles (tenant_id, user_id, store_id, role_id)
			SELECT DISTINCT usr.tenant_id, usr.user_id, ?::bigint, usr.role_id
			FROM user_store_roles usr JOIN roles rl ON rl.id = usr.role_id AND rl.code = 'super_admin'
			JOIN users u ON u.id = usr.user_id AND u.deleted_at IS NULL
			WHERE usr.tenant_id = ?`, storeID, tenantID).Error
	})
	return storeID, err
}

func (r *repo) UpdateStore(tenantID, id int64, req StoreRequest) (bool, error) {
	res := r.db.Exec(`UPDATE stores SET name = ?, phone = ?, address = ?, status = ?, updated_at = now()
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		req.Name, nullable(req.Phone), nullable(req.Address), req.Status, tenantID, id)
	return res.RowsAffected > 0, res.Error
}

func (r *repo) ListStaff(tenantID int64) ([]StaffView, error) {
	var users []struct {
		ID          int64
		Username    string
		DisplayName string
		Phone       string
		Status      int16
		LockedUntil *time.Time
	}
	if err := r.db.Raw(`SELECT id, username, display_name, COALESCE(phone, '') AS phone, status, locked_until
		FROM users WHERE tenant_id = ? AND deleted_at IS NULL ORDER BY id`, tenantID).Scan(&users).Error; err != nil {
		return nil, err
	}
	var roles []struct {
		UserID    int64
		StoreID   int64
		StoreName string
		Role      string
	}
	if err := r.db.Raw(`SELECT usr.user_id, usr.store_id, s.name AS store_name, rl.code AS role
		FROM user_store_roles usr
		JOIN stores s ON s.id = usr.store_id AND s.tenant_id = usr.tenant_id AND s.deleted_at IS NULL
		JOIN roles rl ON rl.id = usr.role_id
		WHERE usr.tenant_id = ? ORDER BY usr.store_id`, tenantID).Scan(&roles).Error; err != nil {
		return nil, err
	}
	byUser := map[int64][]StaffRole{}
	for _, rr := range roles {
		byUser[rr.UserID] = append(byUser[rr.UserID], StaffRole{StoreID: rr.StoreID, StoreName: rr.StoreName, Role: rr.Role, RoleName: roleNames[rr.Role]})
	}
	now := time.Now()
	out := make([]StaffView, 0, len(users))
	for _, u := range users {
		v := StaffView{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Phone: u.Phone, Status: u.Status,
			Locked: u.LockedUntil != nil && u.LockedUntil.After(now), Roles: byUser[u.ID]}
		if v.Roles == nil {
			v.Roles = []StaffRole{}
		}
		out = append(out, v)
	}
	return out, nil
}

func insertRoles(tx *gorm.DB, tenantID, userID int64, roles []RoleAssignment) error {
	for _, a := range roles {
		res := tx.Exec(`INSERT INTO user_store_roles (tenant_id, user_id, store_id, role_id)
			SELECT ?, ?, s.id, rl.id FROM stores s, roles rl
			WHERE s.tenant_id = ? AND s.id = ? AND s.deleted_at IS NULL AND rl.code = ?`,
			tenantID, userID, tenantID, a.StoreID, a.Role)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errors.New("org: store or role not found while granting a role")
		}
	}
	return nil
}

func (r *repo) CreateStaff(tenantID int64, req CreateStaffRequest, passwordHash string) (int64, error) {
	var userID int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		avatar := []rune(req.DisplayName)
		var lastStore interface{}
		if len(req.Roles) > 0 {
			lastStore = req.Roles[0].StoreID
		}
		if err := tx.Raw(`INSERT INTO users (tenant_id, username, password_hash, display_name, phone, avatar_text, last_store_id)
			VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, tenantID, req.Username, passwordHash, req.DisplayName,
			nullable(req.Phone), string(avatar[:1]), lastStore).Scan(&userID).Error; err != nil {
			switch {
			case uniqueViolation(err, "uq_users_tenant_username"):
				return errUsernameTaken
			case uniqueViolation(err, "uq_users_tenant_phone"):
				return errPhoneTaken
			}
			return err
		}
		return insertRoles(tx, tenantID, userID, req.Roles)
	})
	return userID, err
}

func (r *repo) UpdateStaff(tenantID, id int64, req UpdateStaffRequest) (bool, error) {
	res := r.db.Exec(`UPDATE users SET display_name = ?, phone = ?, status = ?, updated_at = now()
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, req.DisplayName, nullable(req.Phone), req.Status, tenantID, id)
	if uniqueViolation(res.Error, "uq_users_tenant_phone") {
		return false, errPhoneTaken
	}
	return res.RowsAffected > 0, res.Error
}

func (r *repo) ReplaceRoles(tenantID, userID, onlyStore int64, roles []RoleAssignment) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		del := tx.Exec(`DELETE FROM user_store_roles WHERE tenant_id = ? AND user_id = ? AND (? = 0 OR store_id = ?)`,
			tenantID, userID, onlyStore, onlyStore)
		if del.Error != nil {
			return del.Error
		}
		return insertRoles(tx, tenantID, userID, roles)
	})
}

func (r *repo) SetPassword(tenantID, userID int64, passwordHash string) (bool, error) {
	res := r.db.Exec(`UPDATE users SET password_hash = ?, failed_login_count = 0, locked_until = NULL, updated_at = now()
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, passwordHash, tenantID, userID)
	return res.RowsAffected > 0, res.Error
}
