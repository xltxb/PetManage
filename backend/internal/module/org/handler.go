package org

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler serves /stores, /roles and /staff.
type Handler struct {
	// svc returns the service for one request (pkg/dbscope).
	svc func(*gin.Context) *Service
}

// NewHandler serves every request with the same service (tests).
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: func(*gin.Context) *Service { return svc }}
}

// NewScopedHandler builds the service per request.
func NewScopedHandler(svc func(*gin.Context) *Service) *Handler { return &Handler{svc: svc} }

func actor(c *gin.Context) Actor {
	role, _ := c.Get("role")
	r, _ := role.(string)
	return Actor{TenantID: authctx.TenantID(c), UserID: authctx.UserID(c), StoreID: authctx.StoreID(c), Role: r}
}

func fail(c *gin.Context, err error) {
	if ae, ok := err.(*apperr.AppError); ok {
		response.Error(c, ae)
		return
	}
	response.Error(c, apperr.Internal(err))
}

func id(c *gin.Context) (int64, bool) {
	v, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || v <= 0 {
		response.Error(c, apperr.BadRequest("无效的 ID"))
		return 0, false
	}
	return v, true
}

func bind(c *gin.Context, v interface{}) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return false
	}
	return true
}

func (h *Handler) ListStores(c *gin.Context) {
	out, err := h.svc(c).ListStores(actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, out)
}

func (h *Handler) CreateStore(c *gin.Context) {
	var req StoreRequest
	if !bind(c, &req) {
		return
	}
	out, err := h.svc(c).CreateStore(actor(c), req)
	if err != nil {
		fail(c, err)
		return
	}
	response.SuccessCreated(c, out)
}

func (h *Handler) UpdateStore(c *gin.Context) {
	storeID, ok := id(c)
	var req StoreRequest
	if !ok || !bind(c, &req) {
		return
	}
	out, err := h.svc(c).UpdateStore(actor(c), storeID, req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, out)
}

func (h *Handler) Roles(c *gin.Context) {
	response.Success(c, h.svc(c).AssignableRoles(actor(c)))
}

func (h *Handler) ListStaff(c *gin.Context) {
	out, err := h.svc(c).ListStaff(actor(c))
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, out)
}

func (h *Handler) CreateStaff(c *gin.Context) {
	var req CreateStaffRequest
	if !bind(c, &req) {
		return
	}
	out, err := h.svc(c).CreateStaff(actor(c), req)
	if err != nil {
		fail(c, err)
		return
	}
	response.SuccessCreated(c, out)
}

func (h *Handler) UpdateStaff(c *gin.Context) {
	userID, ok := id(c)
	var req UpdateStaffRequest
	if !ok || !bind(c, &req) {
		return
	}
	out, err := h.svc(c).UpdateStaff(actor(c), userID, req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, out)
}

func (h *Handler) SetRoles(c *gin.Context) {
	userID, ok := id(c)
	var req RolesRequest
	if !ok || !bind(c, &req) {
		return
	}
	out, err := h.svc(c).SetRoles(actor(c), userID, req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, out)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	userID, ok := id(c)
	var req PasswordRequest
	if !ok || !bind(c, &req) {
		return
	}
	if err := h.svc(c).ResetPassword(actor(c), userID, req); err != nil {
		fail(c, err)
		return
	}
	response.Success(c, nil)
}
