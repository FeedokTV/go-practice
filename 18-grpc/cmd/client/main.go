package main

import (
	"context"
	"fmt"
	grpclearn "go-practice/18-grpc"
	"log/slog"
	"os"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("client failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	const id = "8f214361-b875-4394-94f7-4383822275a2"

	c, err := grpclearn.NewClient(logger, "127.0.0.1:8080", 1*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()

	ctx := context.Background()

	var balance int64
	if balance, err = c.Balance(ctx, id); err != nil {
		return nil
	}

	if err := c.Deposit(ctx, id, 100); err != nil {
		return err
	}
	logger.Info("successful deposit", slog.Int64("amount", 100))

	b, err := c.Balance(ctx, id)
	if err != nil {
		return err
	}
	if balance+100 != b {
		return fmt.Errorf("expected balance 100, got %d", b)
	}
	logger.Info("balance requested", slog.Int64("balance", b))

	return nil
}
