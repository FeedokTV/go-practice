package postgresfromgo

import (
	"context"
	"fmt"
	"time"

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
	defer tx.Rollback(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("transaction error: %v", err)
	}

	err = tx.QueryRow(
		ctx,
		`INSERT INTO orders (user_id, price, items) 
		VALUES ($1, $2, $3) 
		RETURNING id, created_at`, userID, price, items).Scan(&order.ID, &order.CreatedAt)

	if err != nil {
		return Order{}, fmt.Errorf("error while creating a transaction: %v", err)
	}

	tx.QueryRow(ctx,
		`INSERT INTO payments (user_id, order_id, fee, is_successfull)
		VALUES ($1, $2, $3, true)
		RETURNING id`).Scan()

	order.UserID = userID
	order.Price = price
	order.Items = items

	return order, nil
}
