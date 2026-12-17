package auth

import "github.com/gin-gonic/gin"

// RegisterRoutes registers auth endpoints under /api/v1/auth.
// limit is applied to the unauthenticated credential endpoints; authed (the
// token and tenant checks) guards the endpoints that act on the logged-in
// user. They are passed in because the middleware package depends on this one.
func RegisterRoutes(r *gin.RouterGroup, h *Handler, limit gin.HandlerFunc, authed ...gin.HandlerFunc) {
	with := func(final gin.HandlerFunc) []gin.HandlerFunc {
		return append(append([]gin.HandlerFunc{}, authed...), final)
	}
	auth := r.Group("/auth")
	{
		auth.POST("/login", limit, h.Login)
		auth.POST("/refresh", limit, h.Refresh)
		auth.POST("/switch-store", with(h.SwitchStore)...)
		auth.POST("/logout", with(h.Logout)...)
	}
}
