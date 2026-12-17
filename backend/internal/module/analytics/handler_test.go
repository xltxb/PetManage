package analytics

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestGetReportHandlerUsesTenantFromAuthContext(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &mockRepo{}
	h := NewHandler(NewService(repo))

	r := gin.New()
	r.GET("/api/v1/analytics/report", func(c *gin.Context) {
		c.Set("tenant_id", int64(9))
		c.Set("current_store_id", int64(0)) // super_admin wildcard
		h.GetReport(c)
	})

	req := httptest.NewRequest("GET", "/api/v1/analytics/report?tenant_id=1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", w.Code, w.Body.String())
	}
	if len(repo.seenTenant) != 4 {
		t.Fatalf("repository called %d times, want 4", len(repo.seenTenant))
	}
	for _, id := range repo.seenTenant {
		if id != 9 {
			t.Errorf("repository got tenantID %d, want 9 from auth context", id)
		}
	}
}

func TestGetReportHandlerWithoutStoreDoesNotPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(&mockRepo{}))
	r := gin.New()
	r.GET("/api/v1/analytics/report", func(c *gin.Context) {
		c.Set("tenant_id", int64(1))
		h.GetReport(c)
	})
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/analytics/report", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}
