package auth

import (
	"time"

	"gorm.io/gorm"
)

// Repository defines the data access interface for auth.
type Repository interface {
	FindTenantByCode(code string) (*Tenant, error)
	FindTenantByID(id int64) (*Tenant, error)
	// FindUserByUsername looks the username up within one tenant: usernames
	// are only unique per tenant.
	FindUserByUsername(tenantID int64, username string) (*User, error)
	FindUserByID(id int64) (*User, error)
	FindUserStores(userID int64) ([]StoreInfo, error)
	FindUserPermissions(userID int64, storeID int64) ([]string, error)
	FindUserStoreRole(userID, storeID int64) (*UserStoreRole, error)
	UpdateLastStore(userID, storeID int64) error
	IncrementFailedLogin(userID int64, lockedUntil *time.Time) error
	ResetFailedLogin(userID int64) error
}

type repo struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repo{db: db}
}

func (r *repo) FindTenantByCode(code string) (*Tenant, error) {
	var t Tenant
	err := r.db.Where("code = ? AND deleted_at IS NULL", code).First(&t).Error
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *repo) FindTenantByID(id int64) (*Tenant, error) {
	var t Tenant
	err := r.db.Where("id = ? AND deleted_at IS NULL", id).First(&t).Error
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *repo) FindUserByUsername(tenantID int64, username string) (*User, error) {
	var u User
	err := r.db.Where("tenant_id = ? AND username = ? AND status = 1", tenantID, username).First(&u).Error
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *repo) FindUserByID(id int64) (*User, error) {
	var u User
	err := r.db.Where("id = ? AND status = 1", id).First(&u).Error
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *repo) FindUserStores(userID int64) ([]StoreInfo, error) {
	var stores []StoreInfo
	err := r.db.Table("user_store_roles usr").
		Select("s.id, s.name, r.code as role").
		Joins("JOIN users u ON u.id = usr.user_id").
		Joins("JOIN stores s ON s.id = usr.store_id AND s.tenant_id = u.tenant_id AND s.deleted_at IS NULL AND s.status = 1").
		Joins("JOIN roles r ON r.id = usr.role_id").
		Where("usr.user_id = ?", userID).
		Scan(&stores).Error
	return stores, err
}

func (r *repo) FindUserPermissions(userID int64, storeID int64) ([]string, error) {
	var perms []string
	err := r.db.Table("user_store_roles usr").
		Select("DISTINCT p.code").
		Joins("JOIN role_permissions rp ON rp.role_id = usr.role_id").
		Joins("JOIN permissions p ON p.id = rp.permission_id").
		Where("usr.user_id = ? AND usr.store_id = ?", userID, storeID).
		Pluck("p.code", &perms).Error
	return perms, err
}

func (r *repo) FindUserStoreRole(userID, storeID int64) (*UserStoreRole, error) {
	var usr UserStoreRole
	err := r.db.Preload("Role").
		Where("user_id = ? AND store_id = ?", userID, storeID).
		Where("EXISTS (SELECT 1 FROM users u JOIN stores s ON s.tenant_id = u.tenant_id WHERE u.id = user_store_roles.user_id AND s.id = user_store_roles.store_id)").
		First(&usr).Error
	if err != nil {
		return nil, err
	}
	return &usr, nil
}

func (r *repo) UpdateLastStore(userID, storeID int64) error {
	return r.db.Model(&User{}).Where("id = ?", userID).
		Update("last_store_id", storeID).Error
}

func (r *repo) IncrementFailedLogin(userID int64, lockedUntil *time.Time) error {
	updates := map[string]interface{}{
		"failed_login_count": gorm.Expr("failed_login_count + 1"),
	}
	if lockedUntil != nil {
		updates["locked_until"] = lockedUntil
	}
	return r.db.Model(&User{}).Where("id = ?", userID).Updates(updates).Error
}

func (r *repo) ResetFailedLogin(userID int64) error {
	return r.db.Model(&User{}).Where("id = ?", userID).Updates(map[string]interface{}{
		"failed_login_count": 0,
		"locked_until":       nil,
	}).Error
}
