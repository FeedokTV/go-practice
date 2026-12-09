package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

var pool *pgxpool.Pool

func healthHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		err := pool.Ping(r.Context())
		if err != nil {
			w.WriteHeader(503)
			w.Write([]byte(`{'status':'unhealthy'}`))
			return
		}

		w.WriteHeader(200)
		w.Write([]byte(`{'status':'ok'}`))
	})
}

func main() {
	ctx := context.Background()

	dbUser, ok := os.LookupEnv("POSTGRES_USER")
	if !ok {
		log.Fatalf("could not find POSTGRES_USER env")
	}

	dbPassword, ok := os.LookupEnv("POSTGRES_PASSWORD")
	if !ok {
		log.Fatalf("could not find POSTGRES_PASSWORD env")
	}

	dbName, ok := os.LookupEnv("POSTGRES_DB")
	if !ok {
		log.Fatalf("could not find POSTGRES_DB env")
	}

	dbHost, ok := os.LookupEnv("POSTGRES_HOST")
	if !ok {
		log.Fatalf("could not find POSTGRES_DB env")
	}

	dsn := fmt.Sprintf("postgres://%s:%s@%s:5432/%s",
		dbUser, dbPassword, dbHost, dbName)

	var err error
	pool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("could not open pool: %v", err)
	}

	err = pool.Ping(ctx)
	if err != nil {
		log.Fatalf("could not ping pool: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /health", healthHandler())

	fmt.Println("Starting server on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatalf("server returned error: %v", err)
	}
}
