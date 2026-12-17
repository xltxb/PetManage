package auth

// LoginRequest is the POST /auth/login body.
type LoginRequest struct {
	// TenantCode names the merchant. It may be left out when the server has
	// a default tenant (DEFAULT_TENANT_CODE).
	TenantCode string `json:"tenant_code"`
	Username   string `json:"username" binding:"required"`
	Password   string `json:"password" binding:"required"`
}

// LoginResponse is returned on successful login.
type LoginResponse struct {
	AccessToken  string      `json:"access"`
	RefreshToken string      `json:"refresh"`
	Stores       []StoreInfo `json:"stores"`
	// CurrentStoreID is the store the access token is scoped to: the user's
	// last-used store when they still have access to it, else the first.
	CurrentStoreID int64      `json:"current_store_id"`
	Tenant         TenantInfo `json:"tenant"`
}

// TenantInfo is the merchant the user belongs to.
type TenantInfo struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// StoreInfo is a store the user has access to, with their role.
type StoreInfo struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// RefreshRequest is the POST /auth/refresh body.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

// SwitchStoreRequest is the POST /auth/switch-store body.
type SwitchStoreRequest struct {
	StoreID int64 `json:"store_id" binding:"required"`
}

// SwitchStoreResponse returns new tokens scoped to a store.
type SwitchStoreResponse struct {
	AccessToken  string `json:"access"`
	RefreshToken string `json:"refresh"`
}
