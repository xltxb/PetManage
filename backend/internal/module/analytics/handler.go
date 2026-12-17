package analytics

import (
	"time"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/authctx"
	"pawprint/backend/internal/pkg/response"
)

// Handler processes analytics HTTP requests.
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

// GetReport handles GET /api/v1/analytics/report.
// The store comes from StoreScope; 0 (super_admin "*") means all stores of the tenant.
func (h *Handler) GetReport(c *gin.Context) {
	storeID := authctx.StoreID(c)

	startStr := c.Query("start")
	endStr := c.Query("end")

	start, err := time.Parse("2006-01-02", startStr)
	if err != nil {
		start = time.Now().AddDate(-1, 0, 0)
	}
	end, err := time.Parse("2006-01-02", endStr)
	if err != nil {
		end = time.Now()
	}

	report, err := h.svc(c).GetReport(authctx.TenantID(c), storeID, start, end)
	if err != nil {
		if appErr, ok := err.(*apperr.AppError); ok {
			response.Error(c, appErr)
			return
		}
		response.Error(c, apperr.Internal(err))
		return
	}
	response.Success(c, report)
}
