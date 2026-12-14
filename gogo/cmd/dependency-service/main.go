package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"studyflow/config"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/dependency"
	"studyflow/internal/shared"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "health" {
		return shared.CheckGRPC("127.0.0.1:50052")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	taskAddr := config.Env("TASK_GRPC_ADDR", "task-service:50051")
	kafkaBroker := config.Env("KAFKA_BROKER", "kafka:9092")

	db, err := shared.OpenDB(ctx, "dependencies_db", "dependency_app", os.Getenv("DB_PASSWORD"))
	if err != nil {
		return err
	}
	defer db.Close()
	taskConn, err := shared.Dial(taskAddr)
	if err != nil {
		return err
	}
	defer taskConn.Close()

	store := dependency.NewStore(db)
	taskClient := pb.NewTaskServiceClient(taskConn)
	service := dependency.NewService(store, taskClient)

	grpcServer := grpc.NewServer()
	pb.RegisterDependencyServiceServer(grpcServer, dependency.NewRPCServer(service))
	grpcDone, err := shared.ListenGRPC(ctx, ":50052", grpcServer)
	if err != nil {
		return err
	}
	go dependency.ConsumeTasks(ctx, kafkaBroker)
	err = <-grpcDone
	if ctx.Err() != nil {
		return nil
	}
	return err
}
