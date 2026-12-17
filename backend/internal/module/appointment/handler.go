package appointment

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/pagination"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes appointment HTTP requests.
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

// Create handles POST /api/v1/appointments.
func (h *Handler) Create(c *gin.Context) {
	var req CreateAppointmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败: "+err.Error()))
		return
	}

	req.StoreID = authctx.StoreID(c)
	req.CreatedBy = authctx.UserID(c)

	a, err := h.svc(c).Create(authctx.TenantID(c), req)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.SuccessCreated(c, a)
}

// Get handles GET /api/v1/appointments/:id.
func (h *Handler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的预约ID"))
		return
	}

	a, err := h.svc(c).GetView(authctx.TenantID(c), id, authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, a)
}

// List handles GET /api/v1/appointments.
func (h *Handler) List(c *gin.Context) {
	page, pageSize := pagination.Parse(c)

	var req ListRequest
	_ = c.ShouldBindQuery(&req) // ignore binding errors for optional params

	list, total, err := h.svc(c).List(authctx.TenantID(c), authctx.StoreID(c), req.Status, req.DateFrom, req.DateTo, page, pageSize)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.List(c, list, total, page, pageSize)
}

func (h *Handler) WeekSchedule(c *gin.Context) {
	stationID, _ := strconv.ParseInt(c.Query("station_id"), 10, 64)
	weekStartStr := c.Query("week_start")
	if stationID == 0 || weekStartStr == "" {
		response.Error(c, apperr.BadRequest("请提供 station_id 和 week_start"))
		return
	}

	weekStart, err := time.Parse("2006-01-02", weekStartStr)
	if err != nil {
		response.Error(c, apperr.BadRequest("week_start 格式无效，应为 YYYY-MM-DD"))
		return
	}

	schedule, err := h.svc(c).GetWeekSchedule(authctx.TenantID(c), authctx.StoreID(c), stationID, weekStart)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, schedule)
}

// Transition handles POST /api/v1/appointments/:id/transitions.
func (h *Handler) Transition(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的预约ID"))
		return
	}

	var req TransitionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("请提供有效的操作类型"))
		return
	}

	if err := h.svc(c).Transition(authctx.TenantID(c), id, authctx.StoreID(c), req.Action); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// Cancel handles POST /api/v1/appointments/:id/cancel.
func (h *Handler) Cancel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的预约ID"))
		return
	}

	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)

	if err := h.svc(c).Transition(authctx.TenantID(c), id, authctx.StoreID(c), ActionCancel); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}

// AvailableSlots handles GET /api/v1/appointments/available-slots.
// Returns available time slots for a station on a given day.
func (h *Handler) AvailableSlots(c *gin.Context) {
	stationID, _ := strconv.ParseInt(c.Query("station_id"), 10, 64)
	dateStr := c.Query("date") // YYYY-MM-DD

	if stationID == 0 || dateStr == "" {
		response.Error(c, apperr.BadRequest("请提供 station_id 和 date"))
		return
	}

	date, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		response.Error(c, apperr.BadRequest("日期格式无效，应为 YYYY-MM-DD"))
		return
	}

	slots, err := h.svc(c).GetAvailableSlots(authctx.TenantID(c), authctx.StoreID(c), stationID, date)
	if err != nil {
		response.Error(c, apperr.Internal(err))
		return
	}
	response.Success(c, slots)
}

// ServiceOfferings handles GET /api/v1/appointments/service-offerings.
func (h *Handler) ServiceOfferings(c *gin.Context) {
	list, err := h.svc(c).ListServiceOfferings(authctx.TenantID(c), authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, list)
}

// Stations handles GET /api/v1/appointments/stations.
func (h *Handler) Stations(c *gin.Context) {
	list, err := h.svc(c).ListStations(authctx.TenantID(c), authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, list)
}
