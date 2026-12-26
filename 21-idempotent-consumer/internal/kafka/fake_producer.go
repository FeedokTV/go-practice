package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"go-practice/21-idempotent-consumer/internal/domain"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const (
	interval     = time.Second
	flushTimeout = 5 * time.Second
)

type FakeProducer struct {
	client *kgo.Client
	logger *slog.Logger
	topic  string
}

func NewFakeProducer(client *kgo.Client, logger *slog.Logger, topic string) *FakeProducer {
	return &FakeProducer{client: client, logger: logger, topic: topic}
}

func (p *FakeProducer) Produce(ctx context.Context, id, accountID string, amount, cents int) error {
	v, err := json.Marshal(domain.TopupEvent{
		ID:        id,
		AccountID: accountID,
		Amount:    amount,
		Cents:     cents,
	})
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	return p.send(ctx, accountID, v)
}

// ProduceMalformed sends broken JSON to test the DLQ path.
func (p *FakeProducer) ProduceMalformed(ctx context.Context, accountID string) error {
	return p.send(ctx, accountID, []byte(`{"id": "broken",`))
}

func (p *FakeProducer) send(ctx context.Context, accountID string, value []byte) error {
	record := &kgo.Record{Topic: p.topic, Key: []byte(accountID), Value: value}

	if err := p.client.ProduceSync(ctx, record).FirstErr(); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	return nil
}

func (p *FakeProducer) onDelivery(r *kgo.Record, err error) {
	if err != nil {
		p.logger.Error("error sending message to kafka", slog.Any("error", err))
		return
	}
}

func (p *FakeProducer) flush() error {
	ctx, cancel := context.WithTimeout(context.Background(), flushTimeout)
	defer cancel()

	if err := p.client.Flush(ctx); err != nil {
		return fmt.Errorf("flush: %w", err)
	}
	return nil
}
