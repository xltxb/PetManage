// Package org manages a tenant's own stores and staff: 商户管理员 manage all
// stores and staff; 店长 manage the front desk, service and finance staff of
// their current store.
//
// stores, users and user_store_roles are not under row-level security (they
// are read before the tenant is known, at login), so every query here must
// carry the tenant itself.
package org

import "time"

// Role codes.
const (
	RoleSuperAdmin   = "super_admin"
	RoleStoreManager = "store_manager"
	RoleFrontDesk    = "front_desk"
	RoleStaff        = "staff"
	RoleFinance      = "finance"
)

// roleNames are the display names (super_admin shows as 商户管理员).
var roleNames = map[string]string{
	RoleSuperAdmin:   "商户管理员",
	RoleStoreManager: "店长",
	RoleFrontDesk:    "前台",
	RoleStaff:        "服务人员",
	RoleFinance:      "财务",
}

var allRoles = []string{RoleSuperAdmin, RoleStoreManager, RoleFrontDesk, RoleStaff, RoleFinance}

// managerRoles are the roles a 店长 may assign in their own store.
var managerRoles = []string{RoleFrontDesk, RoleStaff, RoleFinance}

// Actor is who makes a request: from the token, never the body.
type Actor struct {
	TenantID int64
	UserID   int64
	StoreID  int64 // the request's store; 0 = super_admin "all stores"
	Role     string
}

// StoreView is a store in the list.
type StoreView struct {
	ID         int64     `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Phone      string    `json:"phone"`
	Address    string    `json:"address"`
	Status     int16     `json:"status"`
	StaffCount int64     `json:"staff_count"`
	CreatedAt  time.Time `json:"created_at"`
}

// StoreRequest is the body of POST and PUT /stores.
type StoreRequest struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Phone   string `json:"phone"`
	Address string `json:"address"`
	Status  int16  `json:"status"`
}

// RoleAssignment grants one role in one store.
type RoleAssignment struct {
	StoreID int64  `json:"store_id"`
	Role    string `json:"role"`
}

// StaffRole is one of a user's roles, for display.
type StaffRole struct {
	StoreID   int64  `json:"store_id"`
	StoreName string `json:"store_name"`
	Role      string `json:"role"`
	RoleName  string `json:"role_name"`
}

// StaffView is a user in the list.
type StaffView struct {
	ID          int64       `json:"id"`
	Username    string      `json:"username"`
	DisplayName string      `json:"display_name"`
	Phone       string      `json:"phone"`
	Status      int16       `json:"status"`
	Locked      bool        `json:"locked"`
	Roles       []StaffRole `json:"roles"`
}

// CreateStaffRequest is the POST /staff body.
type CreateStaffRequest struct {
	Username    string           `json:"username"`
	DisplayName string           `json:"display_name"`
	Phone       string           `json:"phone"`
	Password    string           `json:"password"`
	Roles       []RoleAssignment `json:"roles"`
}

// UpdateStaffRequest is the PUT /staff/:id body.
type UpdateStaffRequest struct {
	DisplayName string `json:"display_name"`
	Phone       string `json:"phone"`
	Status      int16  `json:"status"`
}

// RolesRequest is the PUT /staff/:id/roles body.
type RolesRequest struct {
	Roles []RoleAssignment `json:"roles"`
}

// PasswordRequest is the POST /staff/:id/reset-password body.
type PasswordRequest struct {
	Password string `json:"password"`
}

// RoleOption is an assignable role.
type RoleOption struct {
	Code string `json:"code"`
	Name string `json:"name"`
}
