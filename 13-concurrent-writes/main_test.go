package concurrentwrites_test

import (
	"context"
	"errors"
	concurrentwrites "go-practice/13-concurrent-writes"
	"log"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
)

var testPool *pgxpool.Pool
var testBanking *concurrentwrites.Banking

func createTestAccount(t *testing.T, ctx context.Context, balance int64) concurrentwrites.Account {
	t.Helper()

	acc := concurrentwrites.Account{
		Balance: balance,
	}

	err := testPool.QueryRow(ctx,
		`INSERT INTO accounts (balance) VALUES ($1) RETURNING id`,
		acc.Balance,
	).Scan(&acc.ID)
	if err != nil {
		t.Fatalf("failed to create test account: %v", err)
	}

	return acc
}

func getAccountBalance(t *testing.T, ctx context.Context, accountID string) int64 {
	t.Helper()

	var balance int64
	err := testPool.QueryRow(ctx,
		`SELECT balance FROM accounts WHERE id = $1`,
		accountID,
	).Scan(&balance)
	if err != nil {
		t.Fatalf("failed to get account balance: %v", err)
	}

	return balance
}

func createTestJob(t *testing.T, ctx context.Context, status concurrentwrites.JobStatus) concurrentwrites.Job {
	t.Helper()

	if status == "" {
		status = concurrentwrites.JobStatusPending
	}

	job := concurrentwrites.Job{
		CurrentStatus: status,
	}

	err := testPool.QueryRow(ctx,
		`INSERT INTO jobs (current_status) VALUES ($1) RETURNING id`,
		job.CurrentStatus,
	).Scan(&job.ID)
	if err != nil {
		t.Fatalf("failed to create test job: %v", err)
	}

	return job
}

func TestMain(m *testing.M) {
	ctx := context.Background()

	dsn, ok := os.LookupEnv("TEST_DB_DSN")
	if !ok {
		log.Println("cannot find TEST_DB_DSN in env variables, skipping tests for 12")
		os.Exit(0)
	}

	var err error

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		log.Fatalf("Unable to parse DSN: %v", err)
	}

	config.MaxConns = 10
	testPool, err = pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		log.Fatalf("cannot open test pool: %v", err)
	}

	testBanking = concurrentwrites.NewBanking(testPool)

	code := m.Run()

	testPool.Close()

	os.Exit(code)
}

func TestDebitConditional_EmptyUserID(t *testing.T) {
	err := testBanking.DebitConditional(t.Context(), "", 100)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if err.Error() != "id is empty" {
		t.Errorf("expected empty id error message, got: %s", err.Error())
	}
}

func TestDebitConditional_NotFound(t *testing.T) {
	nonExistentID := uuid.NewString()

	err := testBanking.DebitConditional(t.Context(), nonExistentID, 100)
	if !errors.Is(err, concurrentwrites.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}
}

func TestDebitConditional_BadAmount(t *testing.T) {
	tests := []struct {
		name   string
		amount int
	}{
		{name: "zero amount", amount: 0},
		{name: "negative amount", amount: -50},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := testBanking.DebitConditional(t.Context(), "some-id", tc.amount)
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			expected := "debit amount is less or equals zero"
			if err.Error() != expected {
				t.Errorf("expected %q, got: %q", expected, err.Error())
			}
		})
	}
}

func TestDebitConditional_InsufficientFunds(t *testing.T) {
	tests := []struct {
		name           string
		initialBalance int64
		debitAmount    int
	}{
		{name: "positive balance less than debit", initialBalance: 50, debitAmount: 100},
		{name: "zero balance", initialBalance: 0, debitAmount: 10},
		{name: "negative balance", initialBalance: -20, debitAmount: 10},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			acc := createTestAccount(t, ctx, tc.initialBalance)

			err := testBanking.DebitConditional(ctx, acc.ID, tc.debitAmount)
			if !errors.Is(err, concurrentwrites.ErrInsufficientFunds) {
				t.Fatalf("expected ErrInsufficientFunds, got: %v", err)
			}

			gotBalance := getAccountBalance(t, ctx, acc.ID)
			if gotBalance != tc.initialBalance {
				t.Errorf("expected balance to remain %d, got: %d", tc.initialBalance, gotBalance)
			}
		})
	}
}
func TestDebitConditional_Success(t *testing.T) {
	ctx := t.Context()
	acc := createTestAccount(t, ctx, 100)

	err := testBanking.DebitConditional(ctx, acc.ID, 40)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	gotBalance := getAccountBalance(t, ctx, acc.ID)
	if gotBalance != 60 {
		t.Errorf("expected balance 60, got: %d", gotBalance)
	}
}

func TestDebitConditional_50ConcurrentGorutines(t *testing.T) {
	ctx := t.Context()

	acc := createTestAccount(t, ctx, 1000)

	var errGroup errgroup.Group

	var successfullDebits atomic.Int32
	var refusedDebits atomic.Int32
	for range 50 {
		errGroup.Go(func() error {
			time.Sleep(time.Millisecond * 10)
			err := testBanking.DebitConditional(ctx, acc.ID, 100)
			if err != nil {
				if errors.Is(err, concurrentwrites.ErrInsufficientFunds) {
					refusedDebits.Add(1)
					return nil
				}
				return err
			}

			successfullDebits.Add(1)

			return nil
		})
	}

	err := errGroup.Wait()

	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	if bal := getAccountBalance(t, ctx, acc.ID); bal != 0 {
		t.Errorf("expected zero balance, got: %d", bal)
	}

	if successfullDebits.Load() != 10 {
		t.Errorf("expected 10 successfull debits, got: %d", successfullDebits.Load())
	}

	if refusedDebits.Load() != 40 {
		t.Errorf("expected 40 refused debits, got: %d", refusedDebits.Load())
	}
}

func TestDebitForUpdate_EmptyUserID(t *testing.T) {
	err := testBanking.DebitForUpdate(t.Context(), "", 100)
	if err == nil {
		t.Fatal("expected error, got nil")
	}

	if err.Error() != "id is empty" {
		t.Errorf("expected empty id error message, got: %s", err.Error())
	}
}

func TestDebitForUpdate_BadAmount(t *testing.T) {
	tests := []struct {
		name   string
		amount int
	}{
		{name: "zero amount", amount: 0},
		{name: "negative amount", amount: -50},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := testBanking.DebitForUpdate(t.Context(), "some-id", tc.amount)
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			expected := "debit amount is less or equals zero"
			if err.Error() != expected {
				t.Errorf("expected %q, got: %q", expected, err.Error())
			}
		})
	}
}

func TestDebitForUpdate_NotFound(t *testing.T) {
	nonExistentID := uuid.NewString()

	err := testBanking.DebitForUpdate(t.Context(), nonExistentID, 100)
	if !errors.Is(err, concurrentwrites.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got: %v", err)
	}
}

func TestDebitForUpdate_InsufficientFunds(t *testing.T) {
	tests := []struct {
		name           string
		initialBalance int64
		debitAmount    int
	}{
		{name: "positive balance less than debit", initialBalance: 50, debitAmount: 100},
		{name: "zero balance", initialBalance: 0, debitAmount: 10},
		{name: "negative balance", initialBalance: -20, debitAmount: 10},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			acc := createTestAccount(t, ctx, tc.initialBalance)

			err := testBanking.DebitForUpdate(ctx, acc.ID, tc.debitAmount)
			if !errors.Is(err, concurrentwrites.ErrInsufficientFunds) {
				t.Fatalf("expected ErrInsufficientFunds, got: %v", err)
			}

			gotBalance := getAccountBalance(t, ctx, acc.ID)
			if gotBalance != tc.initialBalance {
				t.Errorf("expected balance to remain %d, got: %d", tc.initialBalance, gotBalance)
			}
		})
	}
}
func TestDebitForUpdate_Success(t *testing.T) {
	ctx := t.Context()
	acc := createTestAccount(t, ctx, 100)

	err := testBanking.DebitForUpdate(ctx, acc.ID, 40)
	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}

	gotBalance := getAccountBalance(t, ctx, acc.ID)
	if gotBalance != 60 {
		t.Errorf("expected balance 60, got: %d", gotBalance)
	}
}

func TestDebitForUpdate_50ConcurrentGorutines(t *testing.T) {
	ctx := t.Context()

	acc := createTestAccount(t, ctx, 1000)

	var errGroup errgroup.Group

	var successfullDebits atomic.Int32
	var refusedDebits atomic.Int32
	for range 50 {
		errGroup.Go(func() error {
			time.Sleep(time.Millisecond * 10)
			err := testBanking.DebitForUpdate(ctx, acc.ID, 100)
			if err != nil {
				if errors.Is(err, concurrentwrites.ErrInsufficientFunds) {
					refusedDebits.Add(1)
					return nil
				}
				return err
			}

			successfullDebits.Add(1)

			return nil
		})
	}

	err := errGroup.Wait()

	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}

	if bal := getAccountBalance(t, ctx, acc.ID); bal != 0 {
		t.Errorf("expected zero balance, got: %d", bal)
	}

	if successfullDebits.Load() != 10 {
		t.Errorf("expected 10 successfull debits, got: %d", successfullDebits.Load())
	}

	if refusedDebits.Load() != 40 {
		t.Errorf("expected 40 refused debits, got: %d", refusedDebits.Load())
	}

}

func TestTwoWorkersProcess1000Jobs(t *testing.T) {
	const totalJobs = 1000
	const workersCount = 2
	const batchLimit = 100

	ctx := t.Context()

	if _, err := testPool.Exec(ctx, `TRUNCATE TABLE jobs RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("failed to truncate jobs table: %v", err)
	}

	expectedIDs := make(map[string]struct{}, totalJobs)
	for range totalJobs {
		id := createTestJob(t, ctx, concurrentwrites.JobStatusPending) // adjust if createTestJob doesn't return ID
		expectedIDs[id.ID] = struct{}{}
	}

	var (
		mu           sync.Mutex
		allProcessed []string
	)

	errGroup, runCtx := errgroup.WithContext(ctx)

	for w := 0; w < workersCount; w++ {
		errGroup.Go(func() error {
			for {
				processed, err := concurrentwrites.Worker(runCtx, testPool, batchLimit)

				if err != nil {
					return err
				}
				if len(processed) == 0 {
					return nil
				}

				mu.Lock()
				allProcessed = append(allProcessed, processed...)
				mu.Unlock()

			}
		})
	}

	if err := errGroup.Wait(); err != nil {
		t.Fatalf("unexpected worker error: %v", err)
	}

	if len(allProcessed) != totalJobs {
		t.Errorf("expected %d total processed jobs, got %d", totalJobs, len(allProcessed))
	}

	seen := make(map[string]struct{}, len(allProcessed))
	for _, id := range allProcessed {
		if _, duplicate := seen[id]; duplicate {
			t.Errorf("job %s was processed more than once", id)
		}
		seen[id] = struct{}{}
	}

	for expectedID := range expectedIDs {
		if _, ok := seen[expectedID]; !ok {
			t.Errorf("job %s was never processed", expectedID)
		}
	}

}
