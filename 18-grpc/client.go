package grpclearn

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	pb "go-practice/18-grpc/ledgerpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Client struct {
	logger  *slog.Logger
	conn    *grpc.ClientConn
	ledger  pb.LedgerClient
	timeout time.Duration
}

func NewClient(logger *slog.Logger, addr string, timeout time.Duration) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("create grpc client: %w", err)
	}
	return &Client{
		logger:  logger,
		conn:    conn,
		ledger:  pb.NewLedgerClient(conn),
		timeout: timeout,
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) Deposit(ctx context.Context, id string, amount int64) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.ledger.DepositBalance(ctx, &pb.DepositBalanceRequest{Id: id, Amount: amount})
	if err != nil {
		return fmt.Errorf("deposit: %w", err)
	}
	if !resp.GetSuccessfull() {
		return fmt.Errorf("deposit: unsuccessful")
	}
	return nil
}

func (c *Client) Balance(ctx context.Context, id string) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	resp, err := c.ledger.GetBalance(ctx, &pb.GetBalanceRequest{Id: id})
	if err != nil {
		return 0, fmt.Errorf("get balance: %w", err)
	}
	return resp.GetBalance(), nil
}
