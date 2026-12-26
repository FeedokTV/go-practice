package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-practice/21-idempotent-consumer/internal/domain"
	"go-practice/21-idempotent-consumer/internal/helpers"
	"go-practice/21-idempotent-consumer/internal/postgres"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	dlqTopic = "ledger-service.dlq"
)

type dlqMessage struct {
	Raw    []byte `json:"raw"`
	Reason string `json:"reason"`
	Offset int64  `json:"offset"`
}

type kafkaClient interface {
	PollFetches(ctx context.Context) kgo.Fetches
	ProduceSync(ctx context.Context, rs ...*kgo.Record) kgo.ProduceResults
	CommitRecords(ctx context.Context, rs ...*kgo.Record) error
}

// Ledger service consumer that polls events from upstream (imaginary topup service).
// Message may be sent in DLQ if: consumer received a malformed JSON; postgres errors appeared after several retries.
// For simplicity this consumer incorporates kafka and postgres logic
type Consumer struct {
	logger *slog.Logger
	client kafkaClient
	repo   *postgres.Repository
}

func NewConsumer(logger *slog.Logger, cl kafkaClient, repo *postgres.Repository) *Consumer {
	return &Consumer{
		logger: logger,
		client: cl,
		repo:   repo,
	}
}

func (c *Consumer) Run(ctx context.Context) error {
	pollErr := c.poll(ctx)
	return pollErr
}

func (c *Consumer) poll(ctx context.Context) error {
	for {
		fetches := c.client.PollFetches(ctx)

		// Need to pass context
		for _, r := range fetches.Records() {
			err := c.handle(ctx, r)
			if err != nil {
				return err
			}
		}

		if ctx.Err() != nil {
			return nil
		}

		if err := fetches.Err(); err != nil {
			return fmt.Errorf("poll: %w", err)
		}
	}
}

func (c *Consumer) handle(ctx context.Context, r *kgo.Record) error {
	var event domain.TopupEvent
	if unmarshalErr := json.Unmarshal(r.Value, &event); unmarshalErr != nil {

		// Send to DLQ
		err := c.toDLQ(ctx, r, "marshal error")
		if err != nil {
			return fmt.Errorf("sending to dlq: %w", err)
		}

		err = c.client.CommitRecords(ctx, r)
		if err != nil {
			return fmt.Errorf("commit record: %w", err)
		}

		c.logger.Error("cannot unmarshal message",
			slog.Any("error", unmarshalErr),
			slog.Int("partition", int(r.Partition)),
			slog.Int64("offset", r.Offset),
			slog.String("raw", string(r.Value)))

		return nil
	}

	c.logger.Debug("consumed event",
		slog.String("id", event.ID),
		slog.String("account_id", event.AccountID),
		slog.Int("amount", event.Amount),
		slog.Int("cents", event.Cents),
		slog.Int("partition", int(r.Partition)),
		slog.Int64("offset", r.Offset))

	var duplicate bool
	topupErr := helpers.RetryJitter(ctx, 100*time.Millisecond, 5*time.Second, 3, func() error {
		err := c.repo.ProceedTopUp(ctx, event)
		if err != nil {
			if errors.Is(err, domain.ErrDuplicateEvent) {
				c.logger.Warn("duplicate event", slog.Any("event", event))
				duplicate = true
				return nil
			}

			c.logger.Warn("topup failed, retrying", slog.Any("error", err))
		}
		return err
	})

	if topupErr != nil {
		if errors.Is(topupErr, context.Canceled) {
			return ctx.Err()
		}

		err := c.toDLQ(ctx, r, "proceeding topup")
		if err != nil {
			return fmt.Errorf("sending to dlq: %w", err)
		}

		err = c.client.CommitRecords(ctx, r)
		if err != nil {
			return fmt.Errorf("commit record: %w", err)
		}

		c.logger.Error("cannot proceed topup",
			slog.Any("error", topupErr),
			slog.Int("partition", int(r.Partition)),
			slog.Int64("offset", r.Offset),
			slog.String("raw", string(r.Value)))

		return nil
	}

	err := c.client.CommitRecords(ctx, r)
	if err != nil {
		return fmt.Errorf("commit record: %w", err)
	}

	if !duplicate {
		c.logger.Debug("consumed event",
			slog.String("id", event.ID),
			slog.Int("partition", int(r.Partition)),
			slog.Int64("offset", r.Offset))
	}

	return nil
}

func (c *Consumer) toDLQ(ctx context.Context, r *kgo.Record, reason string) error {
	dlqM := dlqMessage{
		Raw:    r.Value,
		Reason: reason,
		Offset: r.Offset,
	}

	v, err := json.Marshal(dlqM)
	if err != nil {
		return fmt.Errorf("marshal dlq message: %w", err)
	}

	rDlq := &kgo.Record{Topic: dlqTopic, Key: r.Key, Value: v}

	err = c.client.ProduceSync(ctx, rDlq).FirstErr()
	if err != nil {
		return fmt.Errorf("produce dlq message: %w", err)
	}

	return nil
}
