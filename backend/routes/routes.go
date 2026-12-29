// Package routes wires URLs to middleware and handlers.
package routes

import (
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"livepoll/backend/config"
	"livepoll/backend/handlers"
	"livepoll/backend/middleware"
	"livepoll/backend/models"
)

const maxBodyBytes = 16 << 10

type Dependencies struct {
	Auth    *handlers.AuthHandler
	Polls   *handlers.PollHandler
	Public  *handlers.PublicHandler
	Live    *handlers.LiveHandler
	Health  *handlers.HealthHandler
	Tokens  middleware.TokenVerifier
	Limiter middleware.Limiter
}

func New(cfg config.Config, d Dependencies) (*gin.Engine, error) {
	if cfg.IsProduction() {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	// Forwarding headers are ignored unless the host is configured, because
	// clients could otherwise fake their IP and dodge the rate limits.
	if err := r.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	r.TrustedPlatform = cfg.TrustedPlatformHeader
	r.HandleMethodNotAllowed = true

	r.Use(middleware.RequestLogger(), middleware.Recover(), middleware.SecurityHeaders())
	r.Use(cors.New(cors.Config{
		AllowOrigins:  cfg.AllowedOrigins,
		AllowMethods:  []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
		AllowHeaders:  []string{"Authorization", "Content-Type", "X-Voter-Token"},
		ExposeHeaders: []string{"Retry-After", "X-Request-ID"},
		MaxAge:        12 * time.Hour,
	}))
	r.Use(middleware.LimitBody(maxBodyBytes))

	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, models.NewErrorResponse("NOT_FOUND", "We couldn't find that."))
	})
	r.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, models.NewErrorResponse("METHOD_NOT_ALLOWED", "This method is not supported here."))
	})

	r.GET("/healthz", d.Health.Live)
	r.GET("/readyz", d.Health.Ready)
	r.GET("/ws/polls/:slug", d.Live.Watch)

	limit := func(name string, perMinute int) gin.HandlerFunc {
		return middleware.RateLimit(d.Limiter, name, perMinute)
	}
	api := r.Group("/api/v1")

	auth := api.Group("/auth")
	auth.POST("/signup", limit("auth", cfg.AuthLimitPerMinute), d.Auth.Signup)
	auth.POST("/login", limit("auth", cfg.AuthLimitPerMinute), d.Auth.Login)
	auth.GET("/me", middleware.RequireAuth(d.Tokens), d.Auth.Me)

	polls := api.Group("/polls", middleware.RequireAuth(d.Tokens))
	polls.GET("", d.Polls.List)
	polls.POST("", limit("create", 30), d.Polls.Create)
	polls.GET("/:id", d.Polls.Get)
	polls.PUT("/:id", d.Polls.Update)
	polls.DELETE("/:id", d.Polls.Delete)
	polls.POST("/:id/close", d.Polls.Close)
	polls.POST("/:id/reopen", d.Polls.Reopen)

	public := api.Group("/public", middleware.OptionalAuth(d.Tokens))
	public.POST("/voters", limit("voter", cfg.VoteLimitPerMinute), d.Public.IssueVoter)
	public.GET("/polls/:slug", d.Public.Get)
	public.POST("/polls/:slug/votes", limit("vote", cfg.VoteLimitPerMinute), d.Public.Vote)
	return r, nil
}
