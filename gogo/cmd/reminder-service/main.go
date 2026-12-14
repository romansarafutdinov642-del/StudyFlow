package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"studyflow/config"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/reminder"
	"studyflow/internal/shared"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	taskAddr := config.Env("TASK_GRPC_ADDR", "task-service:50051")
	kafkaBroker := config.Env("KAFKA_BROKER", "kafka:9092")
	checkInterval := config.Duration("REMINDER_INTERVAL", 5*time.Second)
	swaggerOrigin := config.Env("SWAGGER_ORIGIN", "http://localhost:8082")

	db, err := shared.OpenDB(ctx, "reminders_db", "reminder_app", os.Getenv("DB_PASSWORD"))
	if err != nil {
		return err
	}
	defer db.Close()
	taskConn, err := shared.Dial(taskAddr)
	if err != nil {
		return err
	}
	defer taskConn.Close()

	store := reminder.NewStore(db)
	taskClient := pb.NewTaskServiceClient(taskConn)
	service := reminder.NewService(store, taskClient)

	go store.ConsumeTasks(ctx, kafkaBroker)
	go service.Run(ctx, checkInterval)
	handler := service.Handler(shared.Health(db), swaggerOrigin)
	return shared.ServeHTTP(ctx, ":8081", handler)
}
