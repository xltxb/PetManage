package middleware

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/errcode"
	"pawprint/backend/internal/pkg/response"
)

// tenantStatusTTL bounds how long a disabled tenant's tokens keep working.
const tenantStatusTTL = 60 * time.Second

// TenantChecker reports whether a tenant may use the system.
// *auth.Service implements it.
type TenantChecker interface {
	TenantActive(tenantID int64) (bool, error)
}

// statusCache holds recent answers for a short time.
type statusCache interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttl time.Duration) error
}

// memoryCache is a per-process cache. Redis is not used on purpose: this
// check runs on every request, and an unreachable Redis makes each call wait
// out the client's retries. Each server process may be up to one TTL behind.
type memoryCache struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
	now     func() time.Time
}

type memoryEntry struct {
	value   string
	expires time.Time
}

var errCacheMiss = errors.New("cache miss")

func newMemoryCache() *memoryCache {
	return &memoryCache{entries: map[string]memoryEntry{}, now: time.Now}
}

func (m *memoryCache) Get(_ context.Context, key string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if !ok || !m.now().Before(e.expires) {
		delete(m.entries, key)
		return "", errCacheMiss
	}
	return e.value, nil
}

func (m *memoryCache) Set(_ context.Context, key, value string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[key] = memoryEntry{value: value, expires: m.now().Add(ttl)}
	return nil
}

// TenantScope runs after AuthRequired. It refuses requests from a disabled
// tenant; answers are cached for a minute, so disabling takes effect within
// that time.
func TenantScope(checker TenantChecker) gin.HandlerFunc {
	return newTenantScope(checker, newMemoryCache())
}

func newTenantScope(checker TenantChecker, cache statusCache) gin.HandlerFunc {
	return func(c *gin.Context) {
		v, _ := c.Get("tenant_id")
		tenantID, _ := v.(int64)
		if tenantID == 0 {
			response.Error(c, apperr.Unauthorized())
			c.Abort()
			return
		}

		ctx := c.Request.Context()
		key := "tenant:status:" + strconv.FormatInt(tenantID, 10)
		status, err := cache.Get(ctx, key)
		if err != nil {
			active, err := checker.TenantActive(tenantID)
			if err != nil {
				response.Error(c, apperr.Internal(err))
				c.Abort()
				return
			}
			status = "disabled"
			if active {
				status = "active"
			}
			_ = cache.Set(ctx, key, status, tenantStatusTTL)
		}
		if status != "active" {
			response.Error(c, apperr.New(errcode.TenantDisabled, "商户已停用，请联系平台"))
			c.Abort()
			return
		}
		c.Next()
	}
}
