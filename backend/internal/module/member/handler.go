package member

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/pagination"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes member HTTP requests.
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

// List handles GET /api/v1/customers.
func (h *Handler) List(c *gin.Context) {
	keyword := c.Query("keyword")
	page, pageSize := pagination.Parse(c)

	list, total, err := h.svc(c).ListCustomers(authctx.TenantID(c), authctx.StoreID(c), keyword, page, pageSize)
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	response.List(c, list, total, page, pageSize)
}

// Get handles GET /api/v1/customers/:id.
func (h *Handler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	customer, err := h.svc(c).GetCustomer(authctx.TenantID(c), id)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, customer)
}

// Recharge handles POST /api/v1/customers/:id/wallet.
func (h *Handler) Recharge(c *gin.Context) {
	customerID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req WalletRechargeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	req.StoreID = authctx.StoreID(c)

	if err := h.svc(c).Recharge(authctx.TenantID(c), customerID, req.Amount, req.StoreID, authctx.UserID(c), req.Remark); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// AdjustWallet handles PUT /api/v1/customers/:id/wallet.
func (h *Handler) AdjustWallet(c *gin.Context) {
	customerID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req WalletAdjustRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	if err := h.svc(c).WalletAdjust(authctx.TenantID(c), customerID, req.Amount, authctx.StoreID(c), authctx.UserID(c), req.Remark); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}
