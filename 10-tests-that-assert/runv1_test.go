package teststhatassert

import (
	"context"
	"errors"
	"runtime"
	"testing"
)

func TestRunV1ZeroJobsError(t *testing.T) {
	t.Parallel()
	jobs := []Job{}

	processor, _ := normalProcessor()

	err := RunV1(t.Context(), jobs, 1, processor)

	if err == nil {
		t.Fatal("expected error for zero jobs len, got nil")
	}

	if err.Error() != "jobs list must not be empty" {
		t.Errorf("expected error for zero jobs len, got: %v", err.Error())
	}

}

func TestRunV1ZeroMaxWorkersError(t *testing.T) {
	t.Parallel()
	jobs := []Job{"job"}

	processor, _ := normalProcessor()

	err := RunV1(t.Context(), jobs, 0, processor)

	if err == nil {
		t.Fatal("expected error for zero max workers len, got nil")
	}

	if err.Error() != "max workers must be more than zero" {
		t.Errorf("expected error for zero max workers, got: %v", err.Error())
	}

}

func TestRunV1ZeroNilProcessorFuncError(t *testing.T) {
	t.Parallel()
	jobs := []Job{"job"}

	var processor func(j Job) error

	err := RunV1(t.Context(), jobs, 1, processor)

	if err == nil {
		t.Fatal("expected error for nil func, got nil")
	}

	if err.Error() != "process func cannot be nil" {
		t.Errorf("expected error for nil process func, got: %v", err.Error())
	}

}

func TestRunV1WithCanceledContext(t *testing.T) {

	jobs := []Job{"j", "o", "b", "i", "s", "b", "a", "d"}
	maxWorkers := 2

	processor, calls := counterProcessor()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := RunV1(ctx, jobs, maxWorkers, processor)

	if err == nil {
		t.Fatal("expected error for canceled context, got nil")
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected error for canceled context, got: %v", err.Error())
	}

	if calls.Load() > 0 {
		t.Errorf("expected zero calls for procoessor, got %d", calls.Load())
	}
}

func TestRunV1(t *testing.T) {

	jobs := []Job{"j", "o", "b", "i", "s", "b", "a", "d"}
	maxWorkers := 2

	processor, maxInFlight := normalProcessor()

	gorutines := runtime.NumGoroutine()

	err := RunV1(t.Context(), jobs, maxWorkers, processor)

	if err != nil {
		t.Errorf("unexpected error occured for normal run: %v", err)
	}

	if !waitForGoroutines(t, gorutines) {
		t.Errorf("still gorutines after run")
	}

	if *maxInFlight > maxWorkers {
		t.Errorf("in flight gorutines is %d, expected not more than: 2", *maxInFlight)
	}

}

func TestRunV1BreaksAfter2Jobs(t *testing.T) {

	jobs := []Job{"j", "o", "b", "i", "s", "b", "a", "d"}
	maxWorkers := 2

	processor, maxInFlight, calls := breakableProcessor(2)

	gorutines := runtime.NumGoroutine()

	err := RunV1(t.Context(), jobs, maxWorkers, processor)

	if err == nil {
		t.Fatal("expected error got nil")
	}

	if err.Error() != "oopsie" {
		t.Errorf(`unexepcted error, want: "oopsie", got: %v`, err)
	}

	if !waitForGoroutines(t, gorutines) {
		t.Errorf("still gorutines after run")
	}

	if *maxInFlight > maxWorkers {
		t.Errorf("in flight gorutines is %d, expected not more than: 2", *maxInFlight)
	}

	if int(calls.Load()) >= len(jobs) {
		t.Errorf("calls not prematurely, jobs completed: %d", calls.Load())
	}

}

func TestTransfer(t *testing.T) {
	tests := []struct {
		name         string
		sender       Account
		receiver     Account
		amount       int
		wantSender   Account
		wantReceiver Account
		wantErr      error
	}{
		{
			name:         "empty sender ID",
			sender:       Account{ID: "", Balance: 100},
			receiver:     Account{ID: "ABCDEF-12345", Balance: 100},
			amount:       100,
			wantSender:   Account{ID: "", Balance: 100},
			wantReceiver: Account{ID: "ABCDEF-12345", Balance: 100},
			wantErr:      ErrEmptySenderID,
		},
		{
			name:         "empty receiver ID",
			sender:       Account{ID: "ABCDEF-12345", Balance: 100},
			receiver:     Account{ID: "", Balance: 100},
			amount:       100,
			wantSender:   Account{ID: "ABCDEF-12345", Balance: 100},
			wantReceiver: Account{ID: "", Balance: 100},
			wantErr:      ErrEmptyReceiverID,
		},
		{
			name:         "insufficient balance",
			sender:       Account{ID: "ABCDEF-12345", Balance: 50},
			receiver:     Account{ID: "XYZ-98765", Balance: 100},
			amount:       100,
			wantSender:   Account{ID: "ABCDEF-12345", Balance: 50},
			wantReceiver: Account{ID: "XYZ-98765", Balance: 100},
			wantErr:      ErrInsufficientFunds,
		},
		{
			name:         "successful transfer",
			sender:       Account{ID: "ABCDEF-12345", Balance: 150},
			receiver:     Account{ID: "XYZ-98765", Balance: 100},
			amount:       100,
			wantSender:   Account{ID: "ABCDEF-12345", Balance: 50},
			wantReceiver: Account{ID: "XYZ-98765", Balance: 200},
			wantErr:      nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := TransferMoney(&tt.sender, &tt.receiver, tt.amount)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("transfer error: %v, expected: %v", err, tt.wantErr)
			}

			if tt.sender != tt.wantSender {
				t.Errorf("transer sender: %+v, want: %+v", tt.sender, tt.wantSender)
			}

			if tt.receiver != tt.wantReceiver {
				t.Errorf("transer sender: %+v, want: %+v", tt.receiver, tt.wantReceiver)
			}
		})
	}
}
