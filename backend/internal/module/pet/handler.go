package pet

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes pet HTTP requests.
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

// Create handles POST /api/v1/pets.
func (h *Handler) Create(c *gin.Context) {
	var req CreatePetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	p, err := h.svc(c).Create(authctx.TenantID(c), req)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, p)
}

// Get handles GET /api/v1/pets/:id.
func (h *Handler) Get(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	detail, err := h.svc(c).GetDetail(authctx.TenantID(c), id)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, detail)
}

func (h *Handler) Consumption(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	rows, err := h.svc(c).GetConsumptionHistory(authctx.TenantID(c), id)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, rows)
}

// AddHealthRecord handles POST /api/v1/pets/:id/health.
func (h *Handler) AddHealthRecord(c *gin.Context) {
	petID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req HealthRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	req.OperatorID = authctx.UserID(c)
	if err := h.svc(c).AddHealthRecord(authctx.TenantID(c), petID, req); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, nil)
}

// AddWeightRecord handles POST /api/v1/pets/:id/weights.
func (h *Handler) AddWeightRecord(c *gin.Context) {
	petID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req WeightRecordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	if err := h.svc(c).AddWeightRecord(authctx.TenantID(c), petID, req.WeightG, req.RecordedAt); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, nil)
}

// ListByCustomer handles GET /api/v1/customers/:id/pets.
func (h *Handler) ListByCustomer(c *gin.Context) {
	customerID, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	list, err := h.svc(c).ListByCustomer(authctx.TenantID(c), customerID)
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	if list == nil {
		list = []Pet{}
	}
	response.Success(c, list)
}
