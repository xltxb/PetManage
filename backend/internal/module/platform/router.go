package platform

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the console under r (/api/platform). loginLimit
// rate-limits the login endpoint.
func RegisterRoutes(r *gin.RouterGroup, h *Handler, loginLimit gin.HandlerFunc) {
	r.POST("/auth/login", loginLimit, h.Login)
	authed := r.Group("", h.RequireAdmin)
	{
		authed.GET("/tenants", h.ListTenants)
		authed.POST("/tenants", h.CreateTenant)
		authed.POST("/tenants/:id/disable", h.setActive(false))
		authed.POST("/tenants/:id/enable", h.setActive(true))
		authed.POST("/tenants/:id/reset-password", h.ResetPassword)
	}
}
