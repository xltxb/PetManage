package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type fakeCounter struct {
	counts  map[string]int64
	expires map[string]time.Duration
	err     error
}

func newFakeCounter() *fakeCounter {
	return &fakeCounter{counts: map[string]int64{}, expires: map[string]time.Duration{}}
}

func (f *fakeCounter) Incr(_ context.Context, key string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.counts[key]++
	return f.counts[key], nil
}

func (f *fakeCounter) Expire(_ context.Context, key string, d time.Duration) error {
	f.expires[key] = d
	return nil
}

func limitedRouter(counter rateCounter, limit int) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/login", newRateLimiter(counter, "login", limit, time.Minute), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})
	return r
}

func post(r *gin.Engine, ip string) int {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.RemoteAddr = ip + ":1234"
	r.ServeHTTP(w, req)
	return w.Code
}

func TestRateLimiterBlocksAfterLimitPerIP(t *testing.T) {
	counter := newFakeCounter()
	r := limitedRouter(counter, 2)

	for i := 0; i < 2; i++ {
		if code := post(r, "10.0.0.1"); code != http.StatusOK {
			t.Fatalf("request %d status = %d, want 200", i+1, code)
		}
	}
	if code := post(r, "10.0.0.1"); code != http.StatusTooManyRequests {
		t.Fatalf("over-limit status = %d, want 429", code)
	}
	if code := post(r, "10.0.0.2"); code != http.StatusOK {
		t.Fatalf("other IP status = %d, want 200", code)
	}
	if counter.expires["rate:login:ip:10.0.0.1"] != time.Minute {
		t.Fatalf("window not set: %#v", counter.expires)
	}
}

func TestRateLimiterFailsOpenWhenRedisDown(t *testing.T) {
	counter := newFakeCounter()
	counter.err = errors.New("redis down")
	r := limitedRouter(counter, 1)

	for i := 0; i < 3; i++ {
		if code := post(r, "10.0.0.1"); code != http.StatusOK {
			t.Fatalf("status = %d, want 200 when redis is down", code)
		}
	}
}
