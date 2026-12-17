package setting

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSetHandlerRecordsJWTUserNotBodyUpdatedBy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &fakeSettingRepo{}
	h := NewHandler(NewService(repo))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", int64(5))
		c.Set("tenant_id", int64(4))
		c.Set("current_store_id", int64(1))
	})
	r.PUT("/settings/:key", h.Set)

	w := httptest.NewRecorder()
	body := `{"value":true,"updated_by":99}`
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/settings/feature.sms_enabled", strings.NewReader(body)))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if repo.upserted == nil || repo.upserted.UpdatedBy == nil || *repo.upserted.UpdatedBy != 5 {
		t.Fatalf("updated_by = %v, want 5 from the JWT", repo.upserted)
	}
	if repo.upserted.TenantID != 4 {
		t.Fatalf("tenant_id = %d, want 4 from the JWT", repo.upserted.TenantID)
	}
	if repo.upserted.StoreID == nil || *repo.upserted.StoreID != 1 {
		t.Fatalf("store_id = %v, want 1", repo.upserted.StoreID)
	}
}
