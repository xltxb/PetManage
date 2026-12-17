package inventory

import (
	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes inventory HTTP requests.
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

// SaleOut handles POST /api/v1/inventory/sale-out.
func (h *Handler) SaleOut(c *gin.Context) {
	var req struct {
		ProductID  int64  `json:"product_id" binding:"required"`
		Quantity   int    `json:"quantity" binding:"required"`
		RefType    string `json:"ref_type"`
		RefID      int64  `json:"ref_id"`
		OperatorID int64  `json:"-"` // set from the JWT, never from the body
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	if err := h.svc(c).SaleOut(authctx.TenantID(c), authctx.StoreID(c), req.ProductID, req.Quantity, authctx.UserID(c), req.RefType, req.RefID); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// PurchaseIn handles POST /api/v1/inventory/purchase-in.
func (h *Handler) PurchaseIn(c *gin.Context) {
	var req struct {
		ProductID  int64  `json:"product_id" binding:"required"`
		Quantity   int    `json:"quantity" binding:"required"`
		RefType    string `json:"ref_type"`
		RefID      int64  `json:"ref_id"`
		OperatorID int64  `json:"-"` // set from the JWT, never from the body
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	if err := h.svc(c).PurchaseIn(authctx.TenantID(c), authctx.StoreID(c), req.ProductID, req.Quantity, authctx.UserID(c), req.RefType, req.RefID); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// Adjust handles POST /api/v1/inventory/adjust.
func (h *Handler) Adjust(c *gin.Context) {
	var req struct {
		ProductID  int64  `json:"product_id" binding:"required"`
		Delta      int    `json:"delta" binding:"required"`
		OperatorID int64  `json:"-"` // set from the JWT, never from the body
		Remark     string `json:"remark" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	if err := h.svc(c).Adjust(authctx.TenantID(c), authctx.StoreID(c), req.ProductID, req.Delta, authctx.UserID(c), req.Remark); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// Alerts handles GET /api/v1/inventory/alerts.
func (h *Handler) Alerts(c *gin.Context) {
	alerts, err := h.svc(c).repo.CheckSafetyStock(authctx.TenantID(c), authctx.StoreID(c))
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	if alerts == nil {
		alerts = []InventoryAlert{}
	}
	response.Success(c, alerts)
}

// Products handles GET /api/v1/inventory/products.
func (h *Handler) Products(c *gin.Context) {
	list, err := h.svc(c).repo.ListStock(authctx.TenantID(c), authctx.StoreID(c))
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	if list == nil {
		list = []ProductStock{}
	}
	response.Success(c, list)
}
