package shared

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/backoff"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
)

const RPCTimeout = 2 * time.Second

func Dial(address string) (*grpc.ClientConn, error) {
	retry := backoff.DefaultConfig
	retry.MaxDelay = time.Second
	return grpc.NewClient("passthrough:///"+address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithConnectParams(grpc.ConnectParams{Backoff: retry, MinConnectTimeout: time.Second}),
		grpc.WithDefaultCallOptions(grpc.WaitForReady(true)),
	)
}

func ListenGRPC(ctx context.Context, address string, server *grpc.Server) (<-chan error, error) {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	healthpb.RegisterHealthServer(server, health.NewServer())
	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		server.Stop()
	}()
	go func() {
		log.Printf("gRPC слушает %s", address)
		done <- server.Serve(listener)
	}()
	return done, nil
}

func CheckGRPC(address string) error {
	conn, err := Dial(address)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), RPCTimeout)
	defer cancel()
	reply, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	if reply.Status != healthpb.HealthCheckResponse_SERVING {
		return ErrUnavailable
	}
	return nil
}

func GRPCError(err error) error {
	switch {
	case errors.Is(err, ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, ErrConflict):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, ErrUnavailable):
		return status.Error(codes.Unavailable, ErrUnavailable.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		log.Printf("gRPC: %v", err)
		return status.Error(codes.Internal, "внутренняя ошибка сервера")
	}
}

func FromGRPC(err error) error {
	if err == nil {
		return nil
	}
	rpc := status.Convert(err)
	switch rpc.Code() {
	case codes.InvalidArgument:
		return fmt.Errorf("%s: %w", rpc.Message(), ErrInvalid)
	case codes.NotFound:
		return ErrNotFound
	case codes.AlreadyExists, codes.FailedPrecondition:
		return fmt.Errorf("%s: %w", rpc.Message(), ErrConflict)
	case codes.Canceled, codes.DeadlineExceeded, codes.Unavailable:
		log.Printf("Вызов gRPC: %v", err)
		return ErrUnavailable
	default:
		return err
	}
}
