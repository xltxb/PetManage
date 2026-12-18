// Package platform is the platform operator's console API: operators (not
// tenant staff) sign in here to list, onboard, disable and re-enable tenants.
package platform

import "time"

// Admin mirrors platform_admins.
type Admin struct {
	ID           int64
	Username     string
	PasswordHash string
	Status       int16
}

// TenantView is one tenant in the console.
type TenantView struct {
	ID         int64     `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Status     int16     `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
	StoreCount int64     `json:"store_count"`
	UserCount  int64     `json:"user_count"`
}

// CreateTenantRequest is the POST /tenants body.
type CreateTenantRequest struct {
	Code             string `json:"code"`
	Name             string `json:"name"`
	StoreName        string `json:"store_name"`
	AdminUsername    string `json:"admin_username"`
	AdminPassword    string `json:"admin_password"`
	AdminDisplayName string `json:"admin_display_name"`
}

// LoginRequest is the POST /auth/login body.
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// ResetPasswordRequest is the POST /tenants/:id/reset-password body.
type ResetPasswordRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}
