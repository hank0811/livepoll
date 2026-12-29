package middleware

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"

	"livepoll/backend/models"
)

// RequestLogger writes one structured line per request. It logs the route
// pattern and never bodies or headers, so passwords and tokens stay out.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		requestID := rand.Text()
		c.Header("X-Request-ID", requestID)
		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		if status >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		attrs := []any{
			"method", c.Request.Method, "route", c.FullPath(), "status", status,
			"duration", time.Since(start).Round(time.Microsecond).String(), "requestId", requestID,
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "error", c.Errors.String())
		}
		slog.Log(c.Request.Context(), level, "request", attrs...)
	}
}

// Recover turns a panic into a 500 response instead of a dropped connection.
func Recover() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, err any) {
		slog.Error("panic", "route", c.FullPath(), "error", err, "stack", string(debug.Stack()))
		c.AbortWithStatusJSON(http.StatusInternalServerError,
			models.NewErrorResponse("INTERNAL", "Something went wrong. Try again."))
	})
}

// SecurityHeaders suit an API that only ever returns JSON.
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

// LimitBody stops oversized request bodies while they are being read.
func LimitBody(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		c.Next()
	}
}
