package auth

import "github.com/gin-gonic/gin"

// RegisterRoutes registers auth endpoints under /api/v1/auth.
// limit is applied to the unauthenticated credential endpoints.
func RegisterRoutes(r *gin.RouterGroup, h *Handler, limit gin.HandlerFunc) {
	auth := r.Group("/auth")
	{
		auth.POST("/login", limit, h.Login)
		auth.POST("/refresh", limit, h.Refresh)
		auth.POST("/switch-store", h.SwitchStore)
		auth.POST("/logout", h.Logout)
	}
}
