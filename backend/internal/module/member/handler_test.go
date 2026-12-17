package member

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRechargeHandlerIgnoresBodyStoreAndRejectsNegative(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newMockRepo()
	repo.customers[1] = &Customer{ID: 1, TenantID: 1, WalletBalance: 20000, TierID: 2}
	h := NewHandler(NewService(repo))
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", int64(5))
		c.Set("tenant_id", int64(1))
		c.Set("current_store_id", int64(1))
	})
	r.POST("/customers/:id/wallet", h.Recharge)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/customers/1/wallet", strings.NewReader(`{"amount":-10000}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("negative recharge status = %d, want 400", w.Code)
	}

	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/customers/1/wallet",
		strings.NewReader(`{"amount":5000,"store_id":2,"operator_id":99}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("recharge status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(repo.txLogs) != 1 {
		t.Fatalf("wallet txs = %d, want 1", len(repo.txLogs))
	}
	tx := repo.txLogs[0]
	if tx.TenantID != 1 {
		t.Fatalf("wallet tx tenant = %d, want 1 (from auth context)", tx.TenantID)
	}
	if tx.StoreID != 1 {
		t.Fatalf("wallet tx store = %d, want 1 (from scope, not body)", tx.StoreID)
	}
	if tx.OperatorID == nil || *tx.OperatorID != 5 {
		t.Fatalf("wallet tx operator = %v, want 5 (from JWT, not body)", tx.OperatorID)
	}
}
