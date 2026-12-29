package middleware

import (
	"context"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"livepoll/backend/models"
)

type Limiter interface {
	Allow(ctx context.Context, bucket string, limit int, window time.Duration) (bool, time.Duration, error)
}

// RateLimit allows a number of requests per minute from one IP address. If
// Redis is down requests are let through: losing the limit for a moment is
// better than refusing every voter.
func RateLimit(limiter Limiter, name string, perMinute int) gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, retryAfter, err := limiter.Allow(c.Request.Context(), name+":"+c.ClientIP(), perMinute, time.Minute)
		if err != nil {
			slog.Warn("rate limiter unavailable", "bucket", name, "error", err)
			c.Next()
			return
		}
		if !allowed {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			c.AbortWithStatusJSON(http.StatusTooManyRequests,
				models.NewErrorResponse("RATE_LIMITED", "Too many attempts. Wait a minute and try again."))
			return
		}
		c.Next()
	}
}
