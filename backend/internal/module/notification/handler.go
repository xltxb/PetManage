package notification

import (
	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes notification HTTP requests.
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

// Send handles POST /api/v1/notifications/send.
func (h *Handler) Send(c *gin.Context) {
	var req struct {
		TemplateCode string            `json:"template_code" binding:"required"`
		Channel      string            `json:"channel" binding:"required"`
		CustomerID   int64             `json:"customer_id"`
		Payload      map[string]string `json:"payload"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Error(c, apperr.BadRequest("参数校验失败"))
		return
	}

	sendReq := SendRequest{
		TenantID:     authctx.TenantID(c),
		StoreID:      authctx.StoreID(c),
		CustomerID:   req.CustomerID,
		TemplateCode: req.TemplateCode,
		Channel:      req.Channel,
		Payload:      req.Payload,
	}

	if err := h.svc(c).Send(sendReq); err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, nil)
}
