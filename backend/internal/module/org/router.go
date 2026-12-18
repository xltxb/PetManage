package org

import (
	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/middleware"
	"pawprint/backend/internal/module/auth"
)

// RegisterRoutes registers /stores (store:manage, 商户管理员 only) and
// /roles, /staff (user:manage, 商户管理员 and 店长).
func RegisterRoutes(r *gin.RouterGroup, h *Handler, authSvc *auth.Service, idem gin.HandlerFunc) {
	stores := middleware.RequirePermission(authSvc, "store:manage")
	users := middleware.RequirePermission(authSvc, "user:manage")

	r.GET("/stores", stores, h.ListStores)
	r.POST("/stores", stores, idem, h.CreateStore)
	r.PUT("/stores/:id", stores, idem, h.UpdateStore)

	r.GET("/roles", users, h.Roles)
	r.GET("/staff", users, h.ListStaff)
	r.POST("/staff", users, idem, h.CreateStaff)
	r.PUT("/staff/:id", users, idem, h.UpdateStaff)
	r.PUT("/staff/:id/roles", users, idem, h.SetRoles)
	r.POST("/staff/:id/reset-password", users, idem, h.ResetPassword)
}
