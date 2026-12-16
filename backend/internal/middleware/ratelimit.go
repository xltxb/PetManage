package middleware

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"pawprint/backend/internal/pkg/apperr"
	"pawprint/backend/internal/pkg/response"
)

// rateCounter is the part of Redis the limiter needs.
type rateCounter interface {
	Incr(ctx context.Context, key string) (int64, error)
	Expire(ctx context.Context, key string, window time.Duration) error
}

type redisCounter struct{ rdb *redis.Client }

func (r redisCounter) Incr(ctx context.Context, key string) (int64, error) {
	return r.rdb.Incr(ctx, key).Result()
}

func (r redisCounter) Expire(ctx context.Context, key string, window time.Duration) error {
	return r.rdb.Expire(ctx, key, window).Err()
}

// RateLimiter limits requests per user (or per client IP before login) within
// a fixed window, using Redis. name separates the counters of different limits.
func RateLimiter(rdb *redis.Client, name string, limit int, window time.Duration) gin.HandlerFunc {
	return newRateLimiter(redisCounter{rdb}, name, limit, window)
}

func newRateLimiter(counter rateCounter, name string, limit int, window time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		key := "rate:" + name + ":ip:" + c.ClientIP()
		if uid, ok := c.Get("user_id"); ok {
			if id, ok := uid.(int64); ok {
				key = "rate:" + name + ":u:" + strconv.FormatInt(id, 10)
			}
		}

		ctx := c.Request.Context()
		count, err := counter.Incr(ctx, key)
		if err != nil {
			c.Next() // fail open: Redis down must not block logins
			return
		}

		if count == 1 {
			_ = counter.Expire(ctx, key, window)
		}

		if count > int64(limit) {
			c.Header("Retry-After", strconv.Itoa(int(window.Seconds())))
			response.Error(c, &apperr.AppError{
				Code:       http.StatusTooManyRequests,
				HTTPStatus: http.StatusTooManyRequests,
				Message:    "请求过于频繁，请稍后再试",
			})
			return
		}

		c.Next()
	}
}
