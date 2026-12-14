package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"studyflow/config"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
	"studyflow/internal/task"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dependencyAddr := config.Env("DEPENDENCY_GRPC_ADDR", "dependency-service:50052")
	redisAddr := config.Env("REDIS_ADDR", "redis:6379")
	cacheTTL := config.Duration("CACHE_TTL", time.Minute)
	kafkaBroker := config.Env("KAFKA_BROKER", "kafka:9092")
	swaggerOrigin := config.Env("SWAGGER_ORIGIN", "http://localhost:8082")

	db, err := shared.OpenDB(ctx, "tasks_db", "task_app", os.Getenv("DB_PASSWORD"))
	if err != nil {
		return err
	}
	defer db.Close()
	dependencyConn, err := shared.Dial(dependencyAddr)
	if err != nil {
		return err
	}
	defer dependencyConn.Close()
	redisClient := redis.NewClient(&redis.Options{
		Addr:                  redisAddr,
		MaxRetries:            -1,
		DialTimeout:           500 * time.Millisecond,
		ReadTimeout:           500 * time.Millisecond,
		WriteTimeout:          500 * time.Millisecond,
		ContextTimeoutEnabled: true,
	})
	defer redisClient.Close()

	store := task.NewStore(db)
	cache := task.NewRedisCache(redisClient, cacheTTL)
	dependencyClient := pb.NewDependencyServiceClient(dependencyConn)
	service := task.NewService(store, cache, dependencyClient, cacheTTL)

	grpcServer := grpc.NewServer()
	pb.RegisterTaskServiceServer(grpcServer, task.NewRPCServer(service))
	grpcDone, err := shared.ListenGRPC(ctx, ":50051", grpcServer)
	if err != nil {
		return err
	}
	go func() {
		if err := <-grpcDone; err != nil && ctx.Err() == nil {
			log.Fatal(err)
		}
	}()
	go store.PublishEvents(ctx, kafkaBroker)
	handler := service.Handler(shared.Health(db), swaggerOrigin)
	return shared.ServeHTTP(ctx, ":8080", handler)
}
