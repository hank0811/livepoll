// Command server runs the LivePoll API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"livepoll/backend/app"
	"livepoll/backend/config"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// ctx ends on Ctrl+C or when the host asks the process to stop.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	application, err := app.New(startCtx, cfg)
	if err != nil {
		return err
	}

	var background sync.WaitGroup
	background.Go(func() { application.Run(ctx) })

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           application.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      75 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("server started", "port", cfg.Port, "env", cfg.Env)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	// Stop accepting requests, let running ones finish, then disconnect.
	slog.Info("shutting down")
	stopCtx, cancelStop := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStop()
	err = server.Shutdown(stopCtx)
	background.Wait()
	return errors.Join(err, application.Close())
}
