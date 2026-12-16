package auth

import "github.com/gin-gonic/gin"

// RegisterRoutes registers auth endpoints under /api/v1/auth.
// limit is applied to the unauthenticated credential endpoints; authRequired
// guards the endpoints that act on the logged-in user. It is passed in
// because the middleware package depends on this one.
func RegisterRoutes(r *gin.RouterGroup, h *Handler, limit, authRequired gin.HandlerFunc) {
	auth := r.Group("/auth")
	{
		auth.POST("/login", limit, h.Login)
		auth.POST("/refresh", limit, h.Refresh)
		auth.POST("/switch-store", authRequired, h.SwitchStore)
		auth.POST("/logout", authRequired, h.Logout)
	}
}
