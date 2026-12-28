package main_test

import (
	"context"
	"log"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	dsn, ok := os.LookupEnv("TEST_DB_DSN")
	if !ok {
		log.Println("TEST_DB_DSN not set, skipping tests")
		return 0
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Printf("parse DSN: %v", err)
		return 1
	}
	config.MaxConns = 10

	testPool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Printf("open test pool: %v", err)
		return 1
	}
	defer testPool.Close()

	if err := testPool.Ping(ctx); err != nil {
		log.Printf("ping test database: %v", err)
		return 1
	}

	return m.Run()
}
