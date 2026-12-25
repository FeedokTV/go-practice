package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"go-practice/20-kafka-mechanics/internal/domain"

	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	topic        = "account-events"
	interval     = time.Millisecond
	flushTimeout = 5 * time.Second
)

type Producer struct {
	client *kgo.Client
	logger *slog.Logger
	users  []string
}

func NewProducer(client *kgo.Client, logger *slog.Logger, users []string) *Producer {
	return &Producer{client: client, logger: logger, users: users}
}

// Produce until context is canceled, then flush the buffer
// Caller owns client and must close it
func (p *Producer) Run(ctx context.Context) error {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return p.flush()
		case <-ticker.C:
			for _, userID := range p.users {
				if err := p.send(userID); err != nil {
					p.logger.Error("cannot send event",
						slog.String("user_id", userID),
						slog.Any("error", err))
				}
			}
		}
	}
}

func (p *Producer) send(userId string) error {
	event, err := domain.GenerateEvent(userId)
	if err != nil {
		return fmt.Errorf("generate event: %w", err)
	}

	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	record := &kgo.Record{Topic: topic, Key: []byte(event.ID), Value: value}

	// a full buffer must not block shutdown.
	// non important manner of evets
	p.client.TryProduce(context.Background(), record, p.onDelivery)
	return nil
}

func (p *Producer) onDelivery(r *kgo.Record, err error) {
	if err != nil {
		p.logger.Error("error sending message to kafka", slog.Any("error", err))
		return
	}
	// p.logger.Debug("sent user action",
	// 	slog.String("key", string(r.Key)),
	// 	slog.Int("partition", int(r.Partition)))
}

func (p *Producer) flush() error {
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()

	if err := p.client.Flush(ctx); err != nil {
		return fmt.Errorf("flush: %w", err)
	}
	return nil
}
