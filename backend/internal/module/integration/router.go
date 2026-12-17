package integration

import (
	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/middleware"
	"pawprint/backend/internal/module/auth"
)

// RegisterRoutes registers /integrations. Only setting managers may see or
// change the tenant's credentials.
func RegisterRoutes(r *gin.RouterGroup, h *Handler, authSvc *auth.Service) {
	g := r.Group("/integrations")
	{
		g.GET("", middleware.RequirePermission(authSvc, "setting:manage"), h.List)
		g.PUT("/:kind", middleware.RequirePermission(authSvc, "setting:manage"), h.Save)
	}
}
