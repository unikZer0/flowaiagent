package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"flow-ai-workforce/backend/internal/handlers"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/redis/go-redis/v9"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL := os.Getenv("DATABASE_URL")
	redisURL := os.Getenv("REDIS_URL")
	if databaseURL == "" || redisURL == "" {
		return errors.New("DATABASE_URL and REDIS_URL are required")
	}

	db, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return errors.New("DATABASE_URL is invalid")
	}
	defer db.Close()

	redisOptions, err := redis.ParseURL(redisURL)
	if err != nil {
		return errors.New("REDIS_URL is invalid")
	}
	cache := redis.NewClient(redisOptions)
	defer cache.Close()

	app := echo.New()
	app.HideBanner = true
	app.GET("/healthz", handlers.Readiness(db.Ping, func(ctx context.Context) error {
		return cache.Ping(ctx).Err()
	}))

	port := os.Getenv("HTTP_PORT")
	if port == "" {
		port = "8180"
	}
	server := &http.Server{
		Addr:              ":" + port,
		Handler:           app,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverResult := make(chan error, 1)
	go func() { serverResult <- server.ListenAndServe() }()

	select {
	case err := <-serverResult:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
