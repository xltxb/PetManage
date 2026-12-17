package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/errcode"
)

type fakeChecker struct {
	active map[int64]bool
	err    error
	calls  int
}

func (f *fakeChecker) TenantActive(id int64) (bool, error) {
	f.calls++
	return f.active[id], f.err
}

type mapCache struct {
	m    map[string]string
	down bool
}

func (c *mapCache) Get(_ context.Context, key string) (string, error) {
	if v, ok := c.m[key]; ok && !c.down {
		return v, nil
	}
	return "", errors.New("miss")
}

func (c *mapCache) Set(_ context.Context, key, value string, _ time.Duration) error {
	if c.down {
		return errors.New("down")
	}
	c.m[key] = value
	return nil
}

// runTenantScope sends one request through the middleware as tenant tid
// (0 = no tenant in the token) and returns the HTTP status and body code.
func runTenantScope(t *testing.T, mw gin.HandlerFunc, tid int64) (int, int) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/x", func(c *gin.Context) {
		if tid != 0 {
			c.Set("tenant_id", tid)
		}
		c.Next()
	}, mw, func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"code": 0}) })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	var body struct{ Code int }
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	return w.Code, body.Code
}

func TestTenantScopeAllowsActiveTenantAndCaches(t *testing.T) {
	checker := &fakeChecker{active: map[int64]bool{1: true}}
	mw := newTenantScope(checker, &mapCache{m: map[string]string{}})
	for i := 0; i < 2; i++ {
		if status, code := runTenantScope(t, mw, 1); status != http.StatusOK || code != 0 {
			t.Fatalf("request %d: %d/%d", i, status, code)
		}
	}
	if checker.calls != 1 {
		t.Fatalf("database asked %d times, want 1 (cached)", checker.calls)
	}
}

func TestTenantScopeRefusesDisabledTenant(t *testing.T) {
	mw := newTenantScope(&fakeChecker{active: map[int64]bool{}}, &mapCache{m: map[string]string{}})
	if _, code := runTenantScope(t, mw, 2); code != errcode.TenantDisabled {
		t.Fatalf("code = %d, want %d", code, errcode.TenantDisabled)
	}
}

func TestTenantScopeWorksWithoutRedis(t *testing.T) {
	checker := &fakeChecker{active: map[int64]bool{1: true}}
	mw := newTenantScope(checker, &mapCache{m: map[string]string{}, down: true})
	for i := 0; i < 2; i++ {
		if _, code := runTenantScope(t, mw, 1); code != 0 {
			t.Fatalf("request %d code = %d", i, code)
		}
	}
	if checker.calls != 2 {
		t.Fatalf("database asked %d times, want every time without cache", checker.calls)
	}
}

func TestTenantScopeNeedsTenantInToken(t *testing.T) {
	mw := newTenantScope(&fakeChecker{active: map[int64]bool{1: true}}, &mapCache{m: map[string]string{}})
	if _, code := runTenantScope(t, mw, 0); code != errcode.Unauthenticated {
		t.Fatalf("code = %d, want %d", code, errcode.Unauthenticated)
	}
}

func TestTenantScopeDatabaseError(t *testing.T) {
	mw := newTenantScope(&fakeChecker{err: errors.New("db down")}, &mapCache{m: map[string]string{}})
	if _, code := runTenantScope(t, mw, 1); code != errcode.InternalError {
		t.Fatalf("code = %d, want %d", code, errcode.InternalError)
	}
}

func TestMemoryCacheExpires(t *testing.T) {
	now := time.Unix(0, 0)
	c := newMemoryCache()
	c.now = func() time.Time { return now }
	ctx := context.Background()
	_ = c.Set(ctx, "k", "active", time.Minute)
	if v, err := c.Get(ctx, "k"); err != nil || v != "active" {
		t.Fatalf("fresh entry: %q %v", v, err)
	}
	now = now.Add(time.Minute)
	if _, err := c.Get(ctx, "k"); err == nil {
		t.Fatal("entry still served after its TTL")
	}
}
