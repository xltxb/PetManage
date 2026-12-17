package setting

import (
	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes settings HTTP requests.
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

// GetAll handles GET /api/v1/settings.
func (h *Handler) GetAll(c *gin.Context) {
	settings, err := h.svc(c).GetAll(authctx.TenantID(c), authctx.StoreID(c))
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, settings)
}

// Get handles GET /api/v1/settings/:key.
func (h *Handler) Get(c *gin.Context) {
	key := c.Param("key")
	val, err := h.svc(c).Get(authctx.TenantID(c), authctx.StoreID(c), key)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, val)
}

// Set handles PUT /api/v1/settings/:key.
func (h *Handler) Set(c *gin.Context) {
	key := c.Param("key")
	var body struct {
		Value interface{} `json:"value" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}
	// The tenant and editor come from the token, never from the request body.
	if err := h.svc(c).Set(authctx.TenantID(c), authctx.StoreID(c), key, body.Value, authctx.UserID(c)); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}
