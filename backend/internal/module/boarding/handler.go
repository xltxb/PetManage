package boarding

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/pagination"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes boarding HTTP requests.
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

// CheckIn handles POST /api/v1/boarding-orders/check-in.
func (h *Handler) CheckIn(c *gin.Context) {
	var req CheckInRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	req.StoreID = authctx.StoreID(c)

	order, err := h.svc(c).CheckIn(authctx.TenantID(c), req)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, order)
}

// CheckOut handles POST /api/v1/boarding-orders/:id/check-out.
func (h *Handler) CheckOut(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的订单ID"))
		return
	}
	resp, err := h.svc(c).CheckOut(authctx.TenantID(c), id, authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, resp)
}

func (h *Handler) Cancel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的订单ID"))
		return
	}

	var req CancelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	if err := h.svc(c).Cancel(authctx.TenantID(c), id, authctx.StoreID(c), authctx.UserID(c), req.Reason); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// List handles GET /api/v1/boarding-orders.
func (h *Handler) List(c *gin.Context) {
	status := c.Query("status")
	page, pageSize := pagination.Parse(c)

	list, total, err := h.svc(c).ListOrders(authctx.TenantID(c), authctx.StoreID(c), status, page, pageSize)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.List(c, list, total, page, pageSize)
}

// Rooms handles GET /api/v1/boarding-orders/rooms.
func (h *Handler) Rooms(c *gin.Context) {
	rooms, err := h.svc(c).ListRooms(authctx.TenantID(c), authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, rooms)
}

// Get handles GET /api/v1/boarding-orders/:id.
func (h *Handler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	order, err := h.svc(c).GetOrder(authctx.TenantID(c), id, authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, order)
}

// PostCareLog handles POST /api/v1/boarding-orders/:id/care-logs.
func (h *Handler) PostCareLog(c *gin.Context) {
	orderID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的订单ID"))
		return
	}

	var req CareLogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	if err := h.svc(c).LogCare(authctx.TenantID(c), orderID, authctx.StoreID(c), req.Task, req.Status, req.Note, authctx.UserID(c)); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, nil)
}

// GetCareLogs handles GET /api/v1/boarding-orders/:id/care-logs.
func (h *Handler) GetCareLogs(c *gin.Context) {
	orderID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	logs, err := h.svc(c).GetCareLogs(authctx.TenantID(c), orderID, authctx.StoreID(c))
	if err != nil {
		if appErr, ok := err.(*apperr.AppError); ok {
			response.Error(c, appErr)
		} else {
			response.Error(c, apperr.Internal(err))
		}
		return
	}
	response.Success(c, logs)
}
