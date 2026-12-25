package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-practice/20-kafka-mechanics/internal/domain"

	"github.com/twmb/franz-go/pkg/kgo"
)

const commitTimeout = 5 * time.Second

type Consumer struct {
	client *kgo.Client
	logger *slog.Logger
}

func NewConsumer(id string, client *kgo.Client, logger *slog.Logger) *Consumer {
	return &Consumer{
		client: client,
		logger: logger.With(slog.String("consumer_id", id)),
	}
}

// Run consume until context is canceled or polling fails, then commit
// Caller owns client and must close it
func (c *Consumer) Run(ctx context.Context) error {
	pollErr := c.poll(ctx)
	return errors.Join(pollErr, c.commit())
}

func (c *Consumer) poll(ctx context.Context) error {
	for {
		fetches := c.client.PollFetches(ctx)

		// Handle records first, so none are committed unhandled
		fetches.EachRecord(c.handle)

		if ctx.Err() != nil {
			return nil
		}
		if err := fetches.Err(); err != nil {
			return fmt.Errorf("poll: %w", err)
		}
	}
}

func (c *Consumer) handle(r *kgo.Record) {
	var event domain.AccountEvent
	if err := json.Unmarshal(r.Value, &event); err != nil {
		c.logger.Error("cannot unmarshal message",
			slog.Any("error", err),
			slog.Int("partition", int(r.Partition)),
			slog.Int64("offset", r.Offset))
		return
	}

	c.logger.Info("consumed event",
		slog.String("user_id", event.ID),
		slog.String("event", string(event.EventType)),
		slog.String("key", string(r.Key)),
		slog.Int("partition", int(r.Partition)),
		slog.Int64("offset", r.Offset))
}

func (c *Consumer) commit() error {
	ctx, cancel := context.WithTimeout(context.Background(), commitTimeout)
	defer cancel()

	if err := c.client.CommitUncommittedOffsets(ctx); err != nil {
		return fmt.Errorf("commit offsets: %w", err)
	}
	return nil
}
