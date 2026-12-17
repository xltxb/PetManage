package settlement

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestRouter(h *Handler, userID, storeID int64) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", userID)
		c.Set("tenant_id", int64(1))
		c.Set("current_store_id", storeID)
	})
	r.POST("/settlements/:id/pay", h.Pay)
	return r
}

func TestPayHandlerUsesJWTUserNotBodyOperator(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	prints := &fakePrintJobs{}
	r := newTestRouter(NewHandler(NewService(repo, WithPrintJobs(prints))), 5, 1)

	w := httptest.NewRecorder()
	body := `{"method":"cash","amount":26800,"operator_id":99}`
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/settlements/1/pay", strings.NewReader(body)))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(prints.jobs) != 1 || prints.jobs[0].OperatorID != 5 {
		t.Fatalf("print jobs = %#v, want operator 5 from the JWT", prints.jobs)
	}
}

func TestPayHandlerRejectsSettlementOfOtherStore(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 1, StoreID: 2, Status: StatusUnpaid, TotalAmount: 26800}
	r := newTestRouter(NewHandler(NewService(repo)), 5, 1)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/settlements/1/pay", strings.NewReader(`{"method":"cash","amount":26800}`)))

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", w.Code, w.Body.String())
	}
	if repo.settlements[1].Status != StatusUnpaid {
		t.Fatalf("other store's settlement was paid")
	}
}

func TestPayHandlerRejectsSettlementOfOtherTenant(t *testing.T) {
	repo := newMockRepo()
	repo.settlements[1] = &Settlement{ID: 1, TenantID: 2, StoreID: 1, Status: StatusUnpaid, TotalAmount: 26800}
	r := newTestRouter(NewHandler(NewService(repo)), 5, 1)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/settlements/1/pay", strings.NewReader(`{"method":"cash","amount":26800}`)))

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body = %s", w.Code, w.Body.String())
	}
	if repo.settlements[1].Status != StatusUnpaid {
		t.Fatalf("other tenant's settlement was paid")
	}
}
