package main

import (
	"context"
	gracefulshutdown "go-practice/16-gracefulshutdown"
	"log"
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

	dsn, ok := os.LookupEnv("TEST_DB_DSN")
	if !ok {
		log.Fatal("TEST_DB_DSN environment variable is required")
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("unable to parse DSN: %v", err)
	}
	config.MaxConns = 10

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatalf("unable to create connection pool: %v", err)
	}
	defer pool.Close()

	// Verify DB connectivity before accepting traffic
	pingCtx, pingCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pingCancel()
	if err := pool.Ping(pingCtx); err != nil {
		log.Fatalf("database ping failed: %v", err)
	}

	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("failed to listen on port 8080: %v", err)
	}

	svc := gracefulshutdown.NewDummyService(pool)
	svc.SetReady(true)

	log.Printf("starting server on %s", ln.Addr().String())

	if err := svc.Run(ctx, ln, 20*time.Second); err != nil {
		log.Printf("server stopped with error: %v", err)
		os.Exit(1)
	}

	log.Println("server stopped gracefully")
}
