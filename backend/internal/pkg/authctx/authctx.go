// Package authctx reads the authenticated identity that the auth middleware
// stores in the gin context. Handlers must take the operator from here, never
// from the request body.
package authctx

import "github.com/gin-gonic/gin"

// UserID returns the authenticated staff user ID, or 0 if absent.
func UserID(c *gin.Context) int64 {
	v, _ := c.Get("user_id")
	id, _ := v.(int64)
	return id
}

// TenantID returns the authenticated user's tenant (merchant) ID, or 0 if
// absent. Every query must be limited to this tenant.
func TenantID(c *gin.Context) int64 {
	v, _ := c.Get("tenant_id")
	id, _ := v.(int64)
	return id
}

// StoreID returns the store the request is scoped to by StoreScope
// (0 means the super_admin "*" wildcard), or 0 if absent.
func StoreID(c *gin.Context) int64 {
	v, _ := c.Get("current_store_id")
	id, _ := v.(int64)
	return id
}
