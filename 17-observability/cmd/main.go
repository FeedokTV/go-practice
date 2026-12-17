package main

import (
	"context"
	observability "go-practice/17-observability"
	"log"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	slog.SetDefault(logger)

	dsn, ok := os.LookupEnv("TEST_DB_DSN")
	if !ok {
		logger.Error("TEST_DB_DSN environment variable is required")
		os.Exit(1)
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("unable to parse DSN: %v", err)
	}
	config.MaxConns = 10

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		logger.Error("error while creating pool", slog.Any("error", err))
		os.Exit(1)
	}
	defer pool.Close()

	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pingCancel()
	if err := pool.Ping(pingCtx); err != nil {
		logger.Error("database ping failed", slog.Any("error", err))
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("failed to listen on port 8080: %v", err)
	}

	svc := observability.NewObservableService(logger, pool)

	log.Printf("running server")
	if err := svc.Run(ctx, ln); err != nil {
		logger.Error("server stopped", slog.Any("error", err))
		os.Exit(1)
	}

	logger.Info("server stopped gracefully")
}
