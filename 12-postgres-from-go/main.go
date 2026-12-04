package postgresfromgo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Order struct {
	ID          string
	UserID      string
	Price       int
	Items       int
	IsDelivered bool
	CreatedAt   time.Time
}

type Payment struct {
	ID            string
	UserID        string
	OrderID       string
	Fee           int
	IsSuccessfull bool
}

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(p *pgxpool.Pool) *Repository {
	return &Repository{
		pool: p,
	}
}

var (
	ErrNotFound = errors.New("entity not found") // so receiver code never implements sql/pgx for it
)

func (r *Repository) CreateOrder(ctx context.Context, userID string, price int, items int, fee int) (Order, error) {
	if userID == "" {
		return Order{}, fmt.Errorf("user id is nil")
	}

	if price < 0 {
		return Order{}, fmt.Errorf("price is less than zero")
	}

	if items <= 0 {
		return Order{}, fmt.Errorf("items is less or than zero")
	}

	if fee < 0 {
		return Order{}, fmt.Errorf("price is less than zero")
	}

	var order Order
	var payment Payment

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("transaction error: %v", err)
	}
	defer tx.Rollback(ctx)

	err = tx.QueryRow(
		ctx,
		`INSERT INTO orders (user_id, price, items) 
		VALUES ($1, $2, $3) 
		RETURNING id, created_at`, userID, price, items).Scan(&order.ID, &order.CreatedAt)

	if err != nil {
		return Order{}, fmt.Errorf("error while creating an order: %v", err)
	}

	err = tx.QueryRow(ctx,
		`INSERT INTO payments (user_id, order_id, fee, is_successfull)
		VALUES ($1, $2, $3, true)
		RETURNING id`, userID, order.ID, fee).Scan(&payment.ID)

	if err != nil {
		return Order{}, fmt.Errorf("error while creating a transaction: %v", err)
	}
	err = tx.Commit(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("commit error: %v", err)
	}

	order.UserID = userID
	order.Price = price
	order.Items = items

	return order, nil
}

func (r *Repository) GetOrder(ctx context.Context, id string) (Order, error) {
	if id == "" {
		return Order{}, fmt.Errorf("id is empty")
	}

	var order Order
	err := r.pool.QueryRow(
		ctx,
		`SELECT id, user_id, price, items, is_delivered, created_at
		FROM orders
		WHERE id = $1`, id).Scan(&order.ID, &order.UserID, &order.Price, &order.Items, &order.IsDelivered, &order.CreatedAt)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}

		return Order{}, fmt.Errorf("error fetching from db: %v", err)
	}

	return order, nil
}

func (r *Repository) ListOrdersByUser(ctx context.Context, userID string) ([]Order, error) {
	if userID == "" {
		return nil, fmt.Errorf("user id is empty")
	}

	rows, err := r.pool.Query(
		ctx,
		`SELECT id, user_id, price, items, is_delivered, created_at
		FROM orders
		WHERE user_id = $1
		ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("error fetching from db: %v", err)
	}
	defer rows.Close()

	orders := []Order{}

	for rows.Next() {
		var order Order
		if err := rows.Scan(
			&order.ID, &order.UserID, &order.Price, &order.Items,
			&order.IsDelivered, &order.CreatedAt); err != nil {
			return orders, fmt.Errorf("error fetching from db: %v", err)
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error fetching from db: %v", err)
	}

	return orders, nil
}
