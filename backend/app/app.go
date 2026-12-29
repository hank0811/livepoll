// Package app connects all parts of the server. main and the integration
// tests both build the application through it, so tests cover the real wiring.
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"livepoll/backend/config"
	"livepoll/backend/handlers"
	"livepoll/backend/models"
	"livepoll/backend/redis"
	"livepoll/backend/repository"
	"livepoll/backend/routes"
	"livepoll/backend/services"
	"livepoll/backend/websocket"
)

type App struct {
	Handler http.Handler

	db      *mongo.Database
	rdb     *goredis.Client
	events  *redis.Events
	hub     *websocket.Hub
	results *services.ResultsService
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	db, err := repository.Connect(ctx, cfg.MongoURI, cfg.MongoDatabase)
	if err != nil {
		return nil, err
	}
	if err := repository.EnsureIndexes(ctx, db); err != nil {
		return nil, err
	}
	rdb, err := redis.NewClient(cfg.RedisURL)
	if err != nil {
		return nil, err
	}
	if err := rdb.Ping(ctx).Err(); err != nil {
		slog.Warn("redis is not reachable yet, starting without it", "error", err)
	}

	keys := redis.Keys{Prefix: cfg.RedisPrefix}
	users, polls, votes := repository.NewUserRepository(db), repository.NewPollRepository(db), repository.NewVoteRepository(db)
	events := redis.NewEvents(rdb, keys)

	// The hub needs snapshots from the poll service, and the poll service
	// broadcasts through the hub. The closures break that circle.
	var hub *websocket.Hub
	live := services.NewLiveBroadcaster(events, func(id string, e models.Event) { hub.Deliver(id, e) })
	results := services.NewResultsService(votes, polls, redis.NewTally(rdb, keys), live)
	pollService := services.NewPollService(polls, votes, results, live)
	hub = websocket.NewHub(events, redis.NewPresence(rdb, keys), pollService.Snapshot)

	tokens := services.NewTokenService(cfg.JWTSecret, cfg.JWTTTL)
	voters := services.NewVoterService(cfg.VoterSecret)
	auth, err := services.NewAuthService(users, tokens)
	if err != nil {
		return nil, err
	}

	router, err := routes.New(cfg, routes.Dependencies{
		Auth:   handlers.NewAuthHandler(auth),
		Polls:  handlers.NewPollHandler(pollService),
		Public: handlers.NewPublicHandler(services.NewVoteService(polls, votes, results, voters), voters),
		Live:   handlers.NewLiveHandler(pollService, hub, cfg.AllowedOrigins),
		Health: &handlers.HealthHandler{
			PingMongo: func(ctx context.Context) error { return db.Client().Ping(ctx, nil) },
			PingRedis: func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		},
		Tokens:  tokens,
		Limiter: redis.NewRateLimiter(rdb, keys),
	})
	if err != nil {
		return nil, err
	}
	return &App{Handler: router, db: db, rdb: rdb, events: events, hub: hub, results: results}, nil
}

// Run starts the background work and blocks until ctx ends.
func (a *App) Run(ctx context.Context) {
	var wg sync.WaitGroup
	wg.Go(func() { a.hub.Run(ctx) })
	wg.Go(func() { a.results.Run(ctx, a.hub.ActivePolls) })
	wg.Go(func() {
		// Resync loads from the databases, so it runs on its own goroutine to
		// keep events for other polls flowing.
		a.events.Listen(ctx, a.hub.Deliver, func(pollID string) { go a.hub.Resync(pollID) })
	})
	wg.Wait()
}

func (a *App) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(a.events.Close(), a.rdb.Close(), a.db.Client().Disconnect(ctx))
}
