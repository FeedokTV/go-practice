package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/twmb/franz-go/pkg/kgo"
	"golang.org/x/sync/errgroup"

	"go-practice/20-kafka-mechanics/internal/kafka"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("run failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	connStr, ok := os.LookupEnv("KAFKA_TEST_BROKERS")
	if !ok {
		return fmt.Errorf("cannot find KAFKA_TEST_BROKERS env variable")
	}

	seeds := []string{connStr}
	producerCl, err := kgo.NewClient(
		kgo.SeedBrokers(seeds...),
		kgo.AllowAutoTopicCreation())
	if err != nil {
		return fmt.Errorf("cannot create producer client: %v", err)
	}
	defer producerCl.Close()

	g, gCtx := errgroup.WithContext(ctx)

	users := make([]string, 30)
	for i := range users {
		users[i] = fmt.Sprintf("user-%d", i+1)
	}
	g.Go(func() error {
		return kafka.NewProducer(producerCl, logger, users).Run(gCtx)
	})

	// First consumer group
	for i := range 2 {
		id := fmt.Sprintf("fraud-consumer-%d", i)

		cl, err := kgo.NewClient(
			kgo.SeedBrokers(seeds...),
			kgo.ClientID(id),
			kgo.ConsumerGroup("fraud-analytics"),
			kgo.ConsumeTopics("account-events"),
		)
		if err != nil {
			logger.Error("cannot create consumer client", slog.Any("error", err))
			stop()
			break
		}

		g.Go(func() error {
			defer cl.Close()
			return kafka.NewConsumer(id, cl, logger).Run(gCtx)
		})
	}

	// Second consumer group
	// Lets make one idling
	for i := range 4 {
		id := fmt.Sprintf("recommendation-consumer-%d", i)

		cl, err := kgo.NewClient(
			kgo.SeedBrokers(seeds...),
			kgo.ClientID(id),
			kgo.ConsumerGroup("recommendation-analytics"),
			kgo.ConsumeTopics("account-events"),
		)
		if err != nil {
			logger.Error("cannot create consumer client", slog.Any("error", err))
			stop()
			break
		}

		g.Go(func() error {
			defer cl.Close()
			return kafka.NewConsumer(id, cl, logger).Run(gCtx)
		})
	}

	if err := g.Wait(); err != nil {
		logger.Error("app failed", slog.Any("error", err))
	}

	return nil
}
