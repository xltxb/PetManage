package dashboard

import (
	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes dashboard HTTP requests.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// GetSummary handles GET /api/v1/dashboard/summary.
func (h *Handler) GetSummary(c *gin.Context) {
	storeID := authctx.StoreID(c)
	if storeID <= 0 {
		response.Error(c, apperr.BadRequest("缺少门店信息"))
		return
	}

	summary, err := h.svc.GetSummary(authctx.TenantID(c), storeID)
	if err != nil {
		response.Error(c, err.(*apperr.AppError))
		return
	}
	response.Success(c, summary)
}
