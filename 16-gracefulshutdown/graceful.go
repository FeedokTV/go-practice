package gracefulshutdown

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

func writeError(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type DummyService struct {
	readyz atomic.Bool
	pool   *pgxpool.Pool
}

func NewDummyService(pool *pgxpool.Pool) *DummyService {
	return &DummyService{
		pool: pool,
	}
}

func (s *DummyService) SetReady(ready bool) {
	s.readyz.Store(ready)
}

func (s *DummyService) readyzHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		var status int
		var response string
		if s.readyz.Load() {
			status = http.StatusOK
			response = `{'status':'ready'}`
		} else {
			status = http.StatusServiceUnavailable
			response = `{'status':'unavailable'}`
		}

		w.WriteHeader(status)
		w.Write([]byte(response))
	})
}

func (s *DummyService) slowHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		time.Sleep(time.Millisecond * 50)
		rows, err := s.pool.Query(r.Context(),
			`SELECT tablename
			FROM pg_catalog.pg_tables
			WHERE schemaname NOT IN ('pg_catalog', 'information_schema')`)
		if err != nil {
			log.Fatalf("error on slow handler doing query: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		defer rows.Close()

		var tables []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				log.Fatalf("error on slow handler scanning tables: %v", err)
				writeError(w, http.StatusInternalServerError, "internal server error")
				return
			}
			tables = append(tables, name)
		}

		time.Sleep(time.Millisecond * 50)

		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(tables); err != nil {
			log.Fatalf("error on slow handler writing response: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
	})
}

func (s *DummyService) RunWorker(ctx context.Context) error {
	errGroup, workerContext := errgroup.WithContext(ctx)

	// Imitating some job
	errGroup.Go(func() error {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-workerContext.Done():
				return nil

			case <-ticker.C:
				fmt.Println("Worker working")
			}
		}
	})

	return errGroup.Wait()
}

func (s *DummyService) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /readyz", s.readyzHandler())
	mux.Handle("GET /slow", s.slowHandler())
	return mux
}

func (s *DummyService) Run(ctx context.Context, ln net.Listener, shutdownTimeout time.Duration) error {
	srv := &http.Server{Handler: s.Routes()}
	g, runCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		return s.RunWorker(runCtx)
	})

	g.Go(func() error {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	s.SetReady(true)

	g.Go(func() error {
		<-runCtx.Done()
		s.SetReady(false)

		// Drain delay
		time.Sleep(time.Second)

		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		return srv.Shutdown(shutdownCtx)
	})

	return g.Wait()
}
