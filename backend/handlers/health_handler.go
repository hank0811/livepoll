package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// HealthHandler reports whether the server and its databases are working.
type HealthHandler struct {
	PingMongo func(context.Context) error
	PingRedis func(context.Context) error
}

// Live only says that the process runs. Hosts use it to decide on restarts,
// and restarting would not help if a database were down.
func (h *HealthHandler) Live(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }

// Ready checks the databases. Without Redis the app still works from MongoDB,
// so that state is reported as degraded and not as a failure.
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
	defer cancel()
	mongoUp, redisUp := h.PingMongo(ctx) == nil, h.PingRedis(ctx) == nil

	status, code := "ok", http.StatusOK
	switch {
	case !mongoUp:
		status, code = "unavailable", http.StatusServiceUnavailable
	case !redisUp:
		status = "degraded"
	}
	c.JSON(code, gin.H{"status": status, "mongodb": mongoUp, "redis": redisUp})
}
