package main

import (
	"context"
	grpclearn "go-practice/18-grpc"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(logger)

	ln, err := net.Listen("tcp", "127.0.0.1:8080")
	if err != nil {
		logger.Error("cannot listen", slog.Any("error", err))
		os.Exit(1)
	}

	srv := grpclearn.NewServer(logger, map[string]int64{
		"8f214361-b875-4394-94f7-4383822275a2": 0,
	})

	if err := srv.Run(ctx, ln); err != nil {
		logger.Error("server stopped with error", slog.Any("error", err))
		os.Exit(1)
	}
}
