package grpclearn

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	pb "go-practice/18-grpc/ledgerpb"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ledgerServer struct {
	pb.UnimplementedLedgerServer
	logger *slog.Logger

	mu sync.Mutex
	db map[string]int64
}

func (s *ledgerServer) DepositBalance(ctx context.Context, req *pb.DepositBalanceRequest) (*pb.DepositBalanceResponse, error) {
	if req.GetAmount() <= 0 {
		return nil, status.Error(codes.InvalidArgument, "amount must be positive")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	bal, ok := s.db[req.GetId()]
	if !ok {
		return nil, status.Error(codes.NotFound, "account not found")
	}

	s.db[req.GetId()] = bal + req.GetAmount()
	return &pb.DepositBalanceResponse{Successfull: true}, nil
}

func (s *ledgerServer) GetBalance(ctx context.Context, req *pb.GetBalanceRequest) (*pb.GeBalanceResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	bal, ok := s.db[req.GetId()]
	if !ok {
		return nil, status.Error(codes.NotFound, "account not found")
	}

	return &pb.GeBalanceResponse{Balance: bal}, nil
}

type Server struct {
	logger *slog.Logger
	grpc   *grpc.Server
}

func LogUnary(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (any, error) {
		t := time.Now()
		res, err := next(ctx, req)

		code := status.Code(err)
		attrs := []any{
			slog.String("method", info.FullMethod),
			slog.String("code", code.String()),
			slog.Duration("duration", time.Since(t)),
		}
		if err != nil {
			attrs = append(attrs, slog.Any("error", err))
		}

		switch code {
		case codes.OK:
			logger.InfoContext(ctx, "rpc", attrs...)
		case codes.InvalidArgument, codes.NotFound, codes.AlreadyExists, codes.FailedPrecondition:
			logger.WarnContext(ctx, "rpc", attrs...)
		default:
			logger.ErrorContext(ctx, "rpc", attrs...)
		}

		return res, err
	}
}

func NewServer(logger *slog.Logger, accounts map[string]int64) *Server {
	g := grpc.NewServer(
		grpc.UnaryInterceptor(LogUnary(logger)),
	)
	pb.RegisterLedgerServer(g, &ledgerServer{logger: logger, db: accounts})
	return &Server{logger: logger, grpc: g}
}

func (s *Server) Run(ctx context.Context, ln net.Listener) error {
	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("server listening", slog.String("addr", ln.Addr().String()))
		errCh <- s.grpc.Serve(ln)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		s.logger.Info("shutting down")
		done := make(chan struct{})
		go func() {
			s.grpc.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			s.logger.Warn("graceful stop timed out, forcing")
			s.grpc.Stop()
		}
		return nil
	}
}
