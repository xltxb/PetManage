package platform

import (
	"strings"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/response"
)

// Handler serves /api/platform.
type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func fail(c *gin.Context, err error) {
	if ae, ok := err.(*apperr.AppError); ok {
		response.Error(c, ae)
		return
	}
	response.Error(c, apperr.Internal(err))
}

// RequireAdmin checks the platform token. Staff tokens are signed with
// another secret and fail here.
func (h *Handler) RequireAdmin(c *gin.Context) {
	parts := strings.SplitN(c.GetHeader("Authorization"), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		response.Error(c, apperr.Unauthorized("请先登录平台后台"))
		c.Abort()
		return
	}
	id, err := h.svc.ParseToken(parts[1])
	if err != nil {
		fail(c, err)
		c.Abort()
		return
	}
	c.Set("platform_admin_id", id)
	c.Next()
}

func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("请输入用户名和密码"))
		return
	}
	data, err := h.svc.Login(req)
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, data)
}

func (h *Handler) ListTenants(c *gin.Context) {
	list, err := h.svc.ListTenants()
	if err != nil {
		fail(c, err)
		return
	}
	response.Success(c, list)
}

func (h *Handler) CreateTenant(c *gin.Context) {
	var req CreateTenantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	view, err := h.svc.CreateTenant(req)
	if err != nil {
		fail(c, err)
		return
	}
	response.SuccessCreated(c, view)
}

func (h *Handler) setActive(active bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := parseID(c.Param("id"))
		if err == nil {
			err = h.svc.SetTenantActive(id, active)
		}
		if err != nil {
			fail(c, err)
			return
		}
		response.Success(c, nil)
	}
}

func (h *Handler) ResetPassword(c *gin.Context) {
	id, err := parseID(c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	if err := h.svc.ResetPassword(id, req); err != nil {
		fail(c, err)
		return
	}
	response.Success(c, nil)
}
