package shared

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func TestPauseCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if Pause(ctx, time.Hour) {
		t.Fatal("пауза должна остановиться при отмене контекста")
	}
}

func TestHTTPShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ServeHTTP(ctx, "127.0.0.1:0", http.NewServeMux()); err != nil {
		t.Fatal(err)
	}
	if err := ServeHTTP(ctx, "127.0.0.1:invalid", http.NewServeMux()); err == nil {
		t.Fatal("сервер принял неверный адрес")
	}
}

func TestGRPCShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	server := grpc.NewServer()
	done, err := ListenGRPC(ctx, "127.0.0.1:0", server)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := server.GetServiceInfo()["grpc.health.v1.Health"]; !found {
		t.Fatal("нужен gRPC healthcheck")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("gRPC-сервер не остановился")
	}
}

func TestGRPCHealthCheck(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	defer server.Stop()
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	go func() { _ = server.Serve(listener) }()

	if err := CheckGRPC(listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
	healthServer.Shutdown()
	if err := CheckGRPC(listener.Addr().String()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("ожидалась ошибка healthcheck: %v", err)
	}
}
