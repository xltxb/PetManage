package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSwitchStoreRouteRunsBehindAuth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := newMockRepo()
	repo.storeRoles[2] = &UserStoreRole{UserID: 1, StoreID: 2, Role: Role{Code: "front_desk"}}
	svc := NewService(repo, "access-secret-32-chars-minimum!!", "refresh-secret-32-chars-minimum!!")

	authCalls := 0
	fakeAuth := func(c *gin.Context) {
		authCalls++
		c.Set("user_id", int64(1))
		c.Set("tenant_id", int64(1))
		c.Next()
	}
	noLimit := func(c *gin.Context) { c.Next() }
	r := gin.New()
	RegisterRoutes(r.Group("/api/v1"), NewHandler(svc), noLimit, fakeAuth)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/auth/switch-store", strings.NewReader(`{"store_id":2}`)))

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if authCalls != 1 {
		t.Fatalf("auth middleware ran %d times, want 1", authCalls)
	}
}
