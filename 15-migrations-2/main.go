package migrations2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errCursorNotFound = errors.New("cursor not found")

func writeError(w http.ResponseWriter, status int, msg string) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

type Order struct {
	ID           string    `json:"id"`
	TotalDollars int       `json:"total_dollars"`
	AmountCents  int       `json:"amount_cents"`
	CreatedAt    time.Time `json:"created_at"`
}

type OrdersResponse struct {
	Orders     []Order `json:"orders"`
	NextCursor string  `json:"next_cursor"`
}

type OrdersHandler struct {
	pool *pgxpool.Pool
}

func NewOrdersHandlers(pool *pgxpool.Pool) *OrdersHandler {
	return &OrdersHandler{
		pool: pool,
	}
}

func (h *OrdersHandler) listOrders(ctx context.Context, cursor string, limit int) ([]Order, error) {
	q := `SELECT id, total_dollars, amount_cents, created_at FROM orders `
	var args []any

	if cursor != "" {
		var cursorTime time.Time
		err := h.pool.QueryRow(ctx,
			`SELECT created_at FROM orders WHERE id=$1`, cursor).Scan(&cursorTime)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errCursorNotFound
		}
		if err != nil {
			return nil, err
		}
		q += `WHERE (created_at, id) < ($1, $2) `
		args = append(args, cursorTime, cursor)
	}

	q += fmt.Sprintf(`ORDER BY created_at DESC, id DESC LIMIT $%d`, len(args)+1)
	args = append(args, limit+1)

	rows, err := h.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]Order, 0, limit+1)
	for rows.Next() {
		var o Order
		if err := rows.Scan(&o.ID, &o.TotalDollars, &o.AmountCents, &o.CreatedAt); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func (h *OrdersHandler) GetOrdersHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		query := r.URL.Query()

		if !query.Has("limit") {
			writeError(w, http.StatusBadRequest, "limit parameter is empty")
			return
		}

		limit, err := strconv.Atoi(query.Get("limit"))
		if err != nil {
			writeError(w, http.StatusBadRequest, "limit is invalid")
			return
		}
		if limit < 1 || limit > 100 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}

		var cursor string
		if query.Has("cursor") {
			cursor = query.Get("cursor")
			if _, err := uuid.Parse(cursor); err != nil {
				writeError(w, http.StatusBadRequest, "cursor is invalid")
				return
			}
		}

		orders, err := h.listOrders(r.Context(), cursor, limit)
		if errors.Is(err, errCursorNotFound) {
			writeError(w, http.StatusNotFound, "not found for cursor")
			return
		}
		if err != nil {
			log.Printf("list orders: %v", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}

		var nextCursor string
		if len(orders) > limit {
			orders = orders[:limit]
			nextCursor = orders[limit-1].ID
		}
		if err := json.NewEncoder(w).Encode(OrdersResponse{
			Orders:     orders,
			NextCursor: nextCursor,
		}); err != nil {
			log.Printf("encode response: %v", err)
		}

	})
}

func main() {
	ctx := context.Background()

	dsn, ok := os.LookupEnv("TEST_DB_DSN")
	if !ok {
		log.Println("cannot find TEST_DB_DSN in env variables, skipping tests for 12")
		os.Exit(0)
	}

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("Unable to parse DSN: %v", err)
	}

	config.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatalf("cannot open test pool: %v", err)
	}

	handler := NewOrdersHandlers(pool)

	mux := http.NewServeMux()

	mux.Handle("GET /orders", handler.GetOrdersHandler())

	fmt.Println("Starting server on :8080")
	if err := http.ListenAndServe("127.0.0.1:8080", mux); err != nil {
		log.Fatalf("server returned error: %v", err)
	}
}
