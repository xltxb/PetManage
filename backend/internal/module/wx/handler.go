package wx

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/response"
)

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

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败: "+err.Error()))
		return
	}

	resp, err := h.svc(c).Login(appIDHeader(c), req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) ServiceOfferings(c *gin.Context) {
	storeID, err := strconv.ParseInt(c.Query("store_id"), 10, 64)
	if err != nil || storeID <= 0 {
		response.Error(c, apperr.BadRequest("请提供有效的 store_id"))
		return
	}

	offerings, err := h.svc(c).ListServiceOfferings(appIDHeader(c), storeID)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, offerings)
}

func (h *Handler) CreateAppointment(c *gin.Context) {
	who, err := h.customerFromHeader(c)
	if err != nil {
		response.Error(c, apperr.Unauthorized("无效的小程序登录态"))
		return
	}

	var req CreateAppointmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败: "+err.Error()))
		return
	}

	appt, err := h.svc(c).CreateAppointment(appIDHeader(c), who, req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.SuccessCreated(c, appt)
}

func (h *Handler) CancelAppointment(c *gin.Context) {
	who, err := h.customerFromHeader(c)
	if err != nil {
		response.Error(c, apperr.Unauthorized("无效的小程序登录态"))
		return
	}
	storeID, err := strconv.ParseInt(c.Query("store_id"), 10, 64)
	if err != nil || storeID <= 0 {
		response.Error(c, apperr.BadRequest("请提供有效的 store_id"))
		return
	}
	appointmentID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.Error(c, apperr.BadRequest("无效的预约ID"))
		return
	}

	if err := h.svc(c).CancelAppointment(appIDHeader(c), who, storeID, appointmentID, time.Now().UTC()); err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) customerFromHeader(c *gin.Context) (CustomerIdentity, error) {
	parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") || parts[1] == "" {
		return CustomerIdentity{}, errors.New("missing customer token")
	}
	return h.svc(c).ParseCustomerToken(parts[1])
}

// appIDHeader is the mini-program's AppID, which names the tenant. The
// mini-program sends it from wx.getAccountInfoSync().miniProgram.appId.
func appIDHeader(c *gin.Context) string {
	return strings.TrimSpace(c.GetHeader("X-Wx-AppId"))
}

func writeError(c *gin.Context, err error) {
	if appErr, ok := err.(*apperr.AppError); ok {
		response.Error(c, appErr)
		return
	}
	response.Error(c, apperr.Internal(err))
}
