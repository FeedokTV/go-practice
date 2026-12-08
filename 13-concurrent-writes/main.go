package concurrentwrites

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Banking struct {
	pool *pgxpool.Pool
}

type Account struct {
	ID      string
	Balance int64
}

type JobStatus string

const (
	JobStatusPending   JobStatus = "pending"
	JobStatusCompleted JobStatus = "completed"
)

type Job struct {
	ID            string
	CurrentStatus JobStatus
}

func NewBanking(pool *pgxpool.Pool) *Banking {
	return &Banking{
		pool: pool,
	}
}

var (
	ErrNotFound            = errors.New("account not found")
	ErrInsufficientFunds   = errors.New("insufficient funds on account balance")
	ErrDuplicateProcessing = errors.New("processing already processed job")
)

func (b *Banking) DebitConditional(ctx context.Context, accountID string, amount int) error {
	if accountID == "" {
		return fmt.Errorf("id is empty")
	}

	if amount <= 0 {
		return fmt.Errorf("debit amount is less or equals zero")
	}

	cmdTag, err := b.pool.Exec(ctx,
		`UPDATE accounts
		SET balance = balance - $1
		WHERE id = $2 AND balance >= $1`,
		amount, accountID)

	if err != nil {
		return fmt.Errorf("db error: %v", err)
	}

	if cmdTag.RowsAffected() == 0 {
		var exists bool
		err := b.pool.QueryRow(
			ctx,
			`SELECT EXISTS (
    	SELECT 1 
    	FROM accounts 
    	WHERE id = $1);`, accountID).Scan(&exists)

		if err != nil {
			return fmt.Errorf("select error: %v", err)
		}

		if !exists {
			return ErrNotFound
		}

		return ErrInsufficientFunds
	}

	return nil
}

func (b *Banking) DebitForUpdate(ctx context.Context, accountID string, amount int) error {
	if accountID == "" {
		return fmt.Errorf("id is empty")
	}

	if amount <= 0 {
		return fmt.Errorf("debit amount is less or equals zero")
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("transaction error: %v", err)
	}
	defer tx.Rollback(ctx)

	var balance int
	err = tx.QueryRow(ctx,
		`SELECT balance FROM accounts WHERE id = $1 FOR UPDATE`,
		accountID).Scan(&balance)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("select for update: %v", err)
	}

	if balance < amount {
		return ErrInsufficientFunds
	}

	cmdTag, err := tx.Exec(ctx, `
		UPDATE accounts
		SET balance = balance - $1
		WHERE id = $2`,
		amount, accountID)

	if err != nil {
		return fmt.Errorf("update balance: %v", err)
	}

	if cmdTag.RowsAffected() == 0 {
		return ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("transaction commit error: %v", err)
	}

	return nil
}

func Worker(ctx context.Context, pool *pgxpool.Pool, jobs int) ([]string, error) {
	tx, err := pool.Begin(ctx)

	if err != nil {
		return nil, fmt.Errorf("transaction error: %v", err)
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`SELECT id, current_status 
		FROM jobs 
		WHERE current_status = 'pending' 
		LIMIT $1 
		FOR UPDATE SKIP LOCKED`, jobs)
	if err != nil {
		return nil, fmt.Errorf("error fetching jobs: %v", err)
	}
	defer rows.Close()

	var claimedJobs []Job
	for rows.Next() {
		var job Job
		if err := rows.Scan(&job.ID, &job.CurrentStatus); err != nil {
			return nil, fmt.Errorf("scan error: %v", err)
		}
		claimedJobs = append(claimedJobs, job)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %v", err)
	}

	if len(claimedJobs) == 0 {
		return nil, nil
	}

	var processedIds []string
	for _, job := range claimedJobs {

		time.Sleep(time.Millisecond)

		_, err := tx.Exec(ctx,
			`UPDATE jobs SET current_status = $1 WHERE id = $2`,
			JobStatusCompleted, job.ID,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to update job %s: %v", job.ID, err)
		}

		processedIds = append(processedIds, job.ID)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("transaction commit error: %v", err)
	}

	return processedIds, nil
}
