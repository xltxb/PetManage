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
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List handles GET /api/v1/customers.
func (h *Handler) List(c *gin.Context) {
	keyword := c.Query("keyword")
	page, pageSize := pagination.Parse(c)

	list, total, err := h.svc.ListCustomers(authctx.TenantID(c), authctx.StoreID(c), keyword, page, pageSize)
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	response.List(c, list, total, page, pageSize)
}

// Get handles GET /api/v1/customers/:id.
func (h *Handler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	customer, err := h.svc.GetCustomer(authctx.TenantID(c), id)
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

	if err := h.svc.Recharge(authctx.TenantID(c), customerID, req.Amount, req.StoreID, authctx.UserID(c), req.Remark); err != nil {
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

	if err := h.svc.WalletAdjust(authctx.TenantID(c), customerID, req.Amount, authctx.StoreID(c), authctx.UserID(c), req.Remark); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}
