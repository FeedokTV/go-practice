package gracefulshutdown

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var testPool *pgxpool.Pool
var testService *DummyService

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()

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

	testService = NewDummyService(testPool)

	return m.Run()
}

func TestGracefulShutdown(t *testing.T) {
	// Bind to port 0 to get a random available port
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	baseURL := "http://" + ln.Addr().String()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	runErrCh := make(chan error, 1)
	go func() {
		runErrCh <- testService.Run(ctx, ln, 5*time.Second)
	}()

	resp, err := http.Get(baseURL + "/readyz")
	if err != nil {
		t.Fatalf("initial readyz request failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 before shutdown, got %d", resp.StatusCode)
	}

	slowRespCh := make(chan *http.Response, 1)
	slowErrCh := make(chan error, 1)
	go func() {
		r, err := http.Get(baseURL + "/slow")
		if err != nil {
			slowErrCh <- err
			return
		}
		slowRespCh <- r
	}()

	time.Sleep(25 * time.Millisecond)

	// Trigger graceful shutdown
	cancel()

	// Verify readyz returns 503 during the drain window
	time.Sleep(10 * time.Millisecond) // Let the shutdown goroutine flip readiness
	readyResp, err := http.Get(baseURL + "/readyz")
	if err != nil {
		t.Fatalf("/readyz request failed during drain window: %v", err)
	}
	readyResp.Body.Close()
	if readyResp.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("expected 503 during shutdown, got %d", readyResp.StatusCode)
	}

	// Verify the in-flight /slow request still finishes with 200
	select {
	case err := <-slowErrCh:
		t.Fatalf("in-flight request failed during shutdown: %v", err)
	case r := <-slowRespCh:
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Errorf("expected 200 for in-flight request, got %d", r.StatusCode)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for in-flight request")
	}

	// Verify Run() exits cleanly and listener is now closed
	select {
	case err := <-runErrCh:
		if err != nil {
			t.Errorf("expected nil error on graceful shutdown, got: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Run() to return")
	}

	client := &http.Client{Timeout: 100 * time.Millisecond}
	if _, err := client.Get(baseURL + "/readyz"); err == nil {
		t.Error("expected readyz to fail after shutdown completed, but it succeeded")
	}
}
