package authctx

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUserIDAndStoreID(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if UserID(c) != 0 || StoreID(c) != 0 {
		t.Fatal("empty context should yield 0")
	}
	c.Set("user_id", int64(7))
	c.Set("current_store_id", int64(3))
	if UserID(c) != 7 || StoreID(c) != 3 {
		t.Fatalf("got user=%d store=%d", UserID(c), StoreID(c))
	}
	c.Set("user_id", "7")
	if UserID(c) != 0 {
		t.Fatal("non-int64 user_id must yield 0")
	}
}

func TestTenantID(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	if TenantID(c) != 0 {
		t.Fatal("empty context should yield 0")
	}
	c.Set("tenant_id", int64(4))
	if TenantID(c) != 4 {
		t.Fatalf("got %d", TenantID(c))
	}
}
