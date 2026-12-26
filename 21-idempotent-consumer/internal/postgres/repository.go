package postgres

import (
	"context"
	"fmt"
	"go-practice/21-idempotent-consumer/internal/domain"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{
		pool: pool,
	}
}

func (r *Repository) ProceedTopUp(ctx context.Context, event domain.TopupEvent) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("transaction error: %v", err)
	}
	defer tx.Rollback(ctx)

	tag, err := tx.Exec(ctx,
		`INSERT INTO processed_events(id, account_id, amount, cents, sended_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO NOTHING`,
		event.ID, event.AccountID, event.Amount, event.Cents, event.SendedAt)
	if err != nil {
		return fmt.Errorf("insert processed_events: %v", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrDuplicateEvent
	}

	_, err = tx.Exec(ctx,
		`UPDATE accounts
		SET balance = balance + $1,
	    cents = cents + $2,
	    updated_at = NOW()
		WHERE id = $3`,
		event.Amount, event.Cents, event.AccountID)

	if err != nil {
		return fmt.Errorf("update account: %v", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit error: %v", err)
	}

	return nil
}
