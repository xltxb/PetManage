package settlement

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/pagination"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes settlement HTTP requests.
type Handler struct {
	// svc returns the service for one request: with row-level security
	// each request has its own database connection (pkg/dbscope).
	svc func(*gin.Context) *Service
}

// NewHandler serves every request with the same service (tests).
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: func(*gin.Context) *Service { return svc }}
}

// NewScopedHandler builds the service per request.
func NewScopedHandler(svc func(*gin.Context) *Service) *Handler {
	return &Handler{svc: svc}
}

// Create handles POST /api/v1/settlements.
func (h *Handler) Create(c *gin.Context) {
	var req CreateSettlementRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	req.StoreID = authctx.StoreID(c)

	s, err := h.svc(c).Create(authctx.TenantID(c), req)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, s)
}

// Pay handles POST /api/v1/settlements/:id/pay.
func (h *Handler) Pay(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req PayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	if err := h.svc(c).Pay(authctx.TenantID(c), id, authctx.StoreID(c), req.Amount, req.Method, authctx.UserID(c)); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// Refund handles POST /api/v1/settlements/:id/refund.
func (h *Handler) Refund(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req RefundRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	if err := h.svc(c).Refund(authctx.TenantID(c), id, authctx.StoreID(c), authctx.UserID(c), req.Reason); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// Void handles POST /api/v1/settlements/:id/void.
func (h *Handler) Void(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)

	if err := h.svc(c).Void(authctx.TenantID(c), id, authctx.StoreID(c)); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// List handles GET /api/v1/settlements.
func (h *Handler) List(c *gin.Context) {
	status := c.Query("status")
	page, pageSize := pagination.Parse(c)

	list, total, err := h.svc(c).repo.ListByStore(authctx.TenantID(c), authctx.StoreID(c), status, page, pageSize)
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	response.List(c, list, total, page, pageSize)
}
