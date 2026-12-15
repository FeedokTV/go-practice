package migrations2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

var testPool *pgxpool.Pool
var testHandler *OrdersHandler

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func seedOrders(t *testing.T, n int) []Order {
	t.Helper()
	ctx := context.Background()

	if _, err := testPool.Exec(ctx, `TRUNCATE orders`); err != nil {
		t.Fatalf("truncate orders: %v", err)
	}
	t.Cleanup(func() {
		if _, err := testPool.Exec(context.Background(), `TRUNCATE orders`); err != nil {
			t.Errorf("cleanup orders: %v", err)
		}
	})

	if n == 0 {
		return []Order{}
	}

	_, err := testPool.Exec(ctx, `
		INSERT INTO orders (id, total_dollars, amount_cents, created_at)
		SELECT gen_random_uuid(), (i * 100) / 100.0, i * 100,
		       now() - (i / 2) * interval '1 minute'
		FROM generate_series(1, $1::int) AS i`, n)
	if err != nil {
		t.Fatalf("seed orders: %v", err)
	}

	rows, err := testPool.Query(ctx, `
		SELECT id, total_dollars, amount_cents, created_at
		FROM orders ORDER BY created_at DESC, id DESC`)
	if err != nil {
		t.Fatalf("read seeded orders: %v", err)
	}
	defer rows.Close()

	orders := make([]Order, 0, n)
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.TotalDollars, &o.AmountCents, &o.CreatedAt); err != nil {
			t.Fatalf("scan seeded order: %v", err)
		}
		orders = append(orders, o)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows err: %v", err)
	}
	return orders
}

type statusError struct {
	Code int
	Body string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("status: got %d, body: %s", e.Code, e.Body)
}

func getOrders(rawQuery string) (OrdersResponse, error) {
	req := httptest.NewRequest(http.MethodGet, "/orders?"+rawQuery, nil)
	rec := httptest.NewRecorder()
	testHandler.GetOrdersHandler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		return OrdersResponse{}, &statusError{Code: rec.Code, Body: rec.Body.String()}
	}
	var resp OrdersResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		return OrdersResponse{}, fmt.Errorf("decode: %w", err)
	}
	return resp, nil
}rj

func assertOrdersEqual(t *testing.T, got, want []Order) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("len mismatch: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.ID != w.ID || g.TotalDollars != w.TotalDollars ||
			g.AmountCents != w.AmountCents || !g.CreatedAt.Equal(w.CreatedAt) {
			t.Fatalf("order %d mismatch:\n got  %+v\n want %+v", i, g, w)
		}
	}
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

	mg, err := migrate.New("file://migrations", dsn)
	if err != nil {
		log.Printf("migration init: %v", err)
		return 1
	}
	defer mg.Close()

	// start clean
	if err := mg.Drop(); err != nil {
		log.Printf("drop: %v", err)
		return 1
	}

	// re-create it
	mg.Close()
	mg, err = migrate.New("file://migrations", dsn)
	if err != nil {
		log.Printf("migration re-init: %v", err)
		return 1
	}

	if err := checkMigrations(ctx, mg); err != nil {
		log.Printf("migrations check: %v", err)
		return 1
	}

	testHandler = NewOrdersHandlers(testPool)

	code := m.Run()

	// optional teardown
	if err := mg.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Printf("migrations down: %v", err)
	}
	return code
}

func checkMigrations(ctx context.Context, mg *migrate.Migrate) error {
	up := func() error {
		if err := mg.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return err
		}
		return nil
	}

	if err := mg.Steps(1); err != nil {
		return fmt.Errorf("steps(1): %w", err)
	}

	order := Order{ID: uuid.NewString(), TotalDollars: 12, AmountCents: 50}
	if err := testPool.QueryRow(ctx,
		`INSERT INTO orders (id, total_dollars, total_cents, created_at) 
		VALUES ($1, $2, $3, now())
		RETURNING created_at`, order.ID, order.TotalDollars, order.AmountCents).Scan(&order.CreatedAt); err != nil {
		return fmt.Errorf("insert: %w", err)
	}

	corresponds := func(step, centsColumn string) error {
		var fetched Order
		q := fmt.Sprintf(
			`SELECT id, total_dollars, %s, created_at FROM orders WHERE id=$1`,
			pgx.Identifier{centsColumn}.Sanitize(),
		)
		if err := testPool.QueryRow(ctx, q, order.ID).
			Scan(&fetched.ID, &fetched.TotalDollars, &fetched.AmountCents, &fetched.CreatedAt); err != nil {
			return fmt.Errorf("%s: %w", step, err)
		}
		if fetched != order {
			return fmt.Errorf("%s: row differs: got %+v, want %+v", step, fetched, order)
		}
		return nil
	}
	if err := up(); err != nil {
		return fmt.Errorf("up: %w", err)
	}
	if err := corresponds("after up", "amount_cents"); err != nil {
		return err
	}
	if err := mg.Steps(-1); err != nil {
		return fmt.Errorf("steps(-1): %w", err)
	}
	if err := corresponds("after rollback", "total_cents"); err != nil {
		return err
	}
	if err := up(); err != nil {
		return fmt.Errorf("up again: %w", err)
	}
	if err := corresponds("after second up", "amount_cents"); err != nil {
		return err
	}

	var exists bool
	if err := testPool.QueryRow(ctx,
		`SELECT EXISTS (
		SELECT 1
		FROM information_schema.columns
		WHERE table_schema = current_schema()
		AND table_name = 'orders'
		AND column_name = 'total_cents');`).Scan(&exists); err != nil {
		return fmt.Errorf("check column exists: %w", err)
	}

	if exists {
		return fmt.Errorf(`check column exists: column 'total_cents' still exists`)
	}

	_, err := testPool.Exec(ctx, `DELETE FROM orders WHERE id=$1`, order.ID)
	return err
}
func TestGetOrders_BadQuery(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{"no queries", ""},
		{"limit letters", "limit=abc"},
		{"limit empty", "limit="},
		{"limit 101", "limit=101"},
		{"limit zero", "limit=0"},
		{"limit and cursor random letters", "limit=abc&cursor=xyz"},
		{"valid limit, cursor random letters", "limit=10&cursor=abcdef"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := getOrders(tc.query)

			var se *statusError
			if !errors.As(err, &se) {
				t.Fatalf("want *statusError, got %v", err)
			}
			if se.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want %d", se.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestGetOrders_FirstPage(t *testing.T) {
	want := seedOrders(t, 60)

	resp, err := getOrders("limit=20")
	if err != nil {
		t.Fatal(err)
	}
	assertOrdersEqual(t, resp.Orders, want[:20])
	if resp.NextCursor != want[19].ID {
		t.Fatalf("next cursor: got %q, want %q", resp.NextCursor, want[19].ID)
	}
}

func TestGetOrders_Empty(t *testing.T) {
	seedOrders(t, 0)

	resp, err := getOrders("limit=20")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Orders == nil || len(resp.Orders) != 0 {
		t.Fatalf("want empty non-nil orders, got %v", resp.Orders)
	}
	if resp.NextCursor != "" {
		t.Fatalf("want empty cursor, got %q", resp.NextCursor)
	}
}

func TestGetOrders_SecondPage(t *testing.T) {
	want := seedOrders(t, 60)

	resp, err := getOrders("limit=20&cursor=" + want[19].ID)
	if err != nil {
		t.Fatal(err)
	}
	assertOrdersEqual(t, resp.Orders, want[20:40])
	if resp.NextCursor != want[39].ID {
		t.Fatalf("next cursor: got %q, want %q", resp.NextCursor, want[39].ID)
	}
}

func TestGetOrders_LastPage(t *testing.T) {
	want := seedOrders(t, 101)

	resp, err := getOrders("limit=100&cursor=" + want[99].ID)
	if err != nil {
		t.Fatal(err)
	}
	assertOrdersEqual(t, resp.Orders, want[100:])
	if resp.NextCursor != "" {
		t.Fatalf("want empty cursor, got %q", resp.NextCursor)
	}
}

func TestGetOrders_ConcurrentWritesAndReads(t *testing.T) {
	original := seedOrders(t, 1000)
	ctx := t.Context()

	fetched := make(chan Order, 1010)

	var errGroup errgroup.Group

	errGroup.Go(func() error {
		nextCursor := ""

		for {
			q := "limit=100"
			if nextCursor != "" {
				q += "&cursor=" + nextCursor
			}

			resp, err := getOrders(q)
			if err != nil {
				return err
			}

			for _, o := range resp.Orders {
				fetched <- o
			}

			if resp.NextCursor == "" {
				return nil
			}

			nextCursor = resp.NextCursor
			time.Sleep(10 * time.Millisecond)
		}
	})

	errGroup.Go(func() error {
		for range 10 {
			_, err := testPool.Exec(ctx,
				`INSERT INTO orders (id, total_dollars, amount_cents, created_at)
				 VALUES (gen_random_uuid(), 1, 15, now())`)
			if err != nil {
				return fmt.Errorf("insert: %w", err)
			}
			time.Sleep(5 * time.Millisecond)
		}
		return nil
	})

	err := errGroup.Wait()
	close(fetched)
	if err != nil {
		t.Fatalf("unexpected error from gorutines: %v", err)
	}

	seen := make(map[string]struct{}, len(fetched))
	for o := range fetched {
		if _, dup := seen[o.ID]; dup {
			t.Fatalf("duplicate order returned: %s", o.ID)
		}
		seen[o.ID] = struct{}{}
	}

	var missing int
	for _, o := range original {
		if _, ok := seen[o.ID]; !ok {
			missing++
			t.Errorf("missing original order: %s", o.ID)
		}
	}
	if missing > 0 {
		t.Fatalf("%d of %d original orders missing", missing, len(original))
	}

}
