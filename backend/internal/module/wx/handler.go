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

// storeIDQuery reads the store_id query parameter.
func storeIDQuery(c *gin.Context) (int64, bool) {
	storeID, err := strconv.ParseInt(c.Query("store_id"), 10, 64)
	if err != nil || storeID <= 0 {
		response.Error(c, apperr.BadRequest("请提供有效的 store_id"))
		return 0, false
	}
	return storeID, true
}

func (h *Handler) Stores(c *gin.Context) {
	stores, err := h.svc(c).ListStores(appIDHeader(c))
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, stores)
}

func (h *Handler) AvailableSlots(c *gin.Context) {
	storeID, ok := storeIDQuery(c)
	if !ok {
		return
	}
	offeringID, err := strconv.ParseInt(c.Query("service_offering_id"), 10, 64)
	if err != nil || offeringID <= 0 {
		response.Error(c, apperr.BadRequest("请提供有效的 service_offering_id"))
		return
	}
	slots, err := h.svc(c).AvailableSlots(appIDHeader(c), storeID, offeringID, c.Query("date"), time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, slots)
}

func (h *Handler) Pets(c *gin.Context) {
	who, err := h.customerFromHeader(c)
	if err != nil {
		response.Error(c, apperr.Unauthorized("无效的小程序登录态"))
		return
	}
	pets, err := h.svc(c).ListPets(appIDHeader(c), who)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, pets)
}

func (h *Handler) CreatePet(c *gin.Context) {
	who, err := h.customerFromHeader(c)
	if err != nil {
		response.Error(c, apperr.Unauthorized("无效的小程序登录态"))
		return
	}
	var req CreatePetRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败: "+err.Error()))
		return
	}
	pet, err := h.svc(c).CreatePet(appIDHeader(c), who, req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.SuccessCreated(c, pet)
}

func (h *Handler) MyAppointments(c *gin.Context) {
	who, err := h.customerFromHeader(c)
	if err != nil {
		response.Error(c, apperr.Unauthorized("无效的小程序登录态"))
		return
	}
	list, err := h.svc(c).MyAppointments(appIDHeader(c), who, time.Now())
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, list)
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

// customer reads the customer token, answering 401 when it is missing or bad.
func (h *Handler) customer(c *gin.Context) (CustomerIdentity, bool) {
	who, err := h.customerFromHeader(c)
	if err != nil {
		response.Error(c, apperr.Unauthorized("无效的小程序登录态"))
		return CustomerIdentity{}, false
	}
	return who, true
}

func pageQuery(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.Query("page"))
	size, _ := strconv.Atoi(c.Query("page_size"))
	return page, size
}

func (h *Handler) Me(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	me, err := h.svc(c).Me(appIDHeader(c), who)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, me)
}

func (h *Handler) ledger(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		who, ok := h.customer(c)
		if !ok {
			return
		}
		page, size := pageQuery(c)
		list, err := h.svc(c).Ledger(appIDHeader(c), who, kind, page, size)
		if err != nil {
			writeError(c, err)
			return
		}
		response.Success(c, list)
	}
}

func (h *Handler) Orders(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	page, size := pageQuery(c)
	list, err := h.svc(c).Orders(appIDHeader(c), who, page, size)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, list)
}

func (h *Handler) BindPhone(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	var req BindPhoneRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("请提供 store_id 和 code"))
		return
	}
	resp, err := h.svc(c).BindPhone(appIDHeader(c), who, req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, resp)
}

func (h *Handler) Messages(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	page, size := pageQuery(c)
	list, err := h.svc(c).Messages(appIDHeader(c), who, page, size)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, list)
}

func (h *Handler) UnreadMessages(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	n, err := h.svc(c).UnreadMessages(appIDHeader(c), who)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, gin.H{"count": n})
}

func (h *Handler) ReadMessages(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	if err := h.svc(c).ReadMessages(appIDHeader(c), who); err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *Handler) SubscribeTemplates(c *gin.Context) {
	storeID, ok := storeIDQuery(c)
	if !ok {
		return
	}
	out, err := h.svc(c).SubscribeTemplates(appIDHeader(c), storeID)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, out)
}

func (h *Handler) Subscribe(c *gin.Context) {
	who, ok := h.customer(c)
	if !ok {
		return
	}
	var req SubscribeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("请提供 store_id"))
		return
	}
	n, err := h.svc(c).Subscribe(appIDHeader(c), who, req)
	if err != nil {
		writeError(c, err)
		return
	}
	response.Success(c, gin.H{"recorded": n})
}
