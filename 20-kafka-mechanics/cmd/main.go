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
	"go-practice/20-kafka-mechanics/internal/logging"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := logging.SetupLogger()
	slog.SetDefault(logger)

	connStr, ok := os.LookupEnv("KAFKA_TEST_BROKERS")
	if !ok {
		logger.Error("cannot find KAFKA_TEST_BROKERS env variable")
		os.Exit(1)
	}

	seeds := []string{connStr}
	producerCl, err := kgo.NewClient(
		kgo.SeedBrokers(seeds...),
		kgo.AllowAutoTopicCreation())
	if err != nil {
		logger.Error("cannot create producer client", slog.Any("error", err))
		os.Exit(1)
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
}
