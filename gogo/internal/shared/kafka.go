package shared

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"
)

const (
	Topic         = "task-events"
	TaskCreated   = "task.created"
	TaskUpdated   = "task.updated"
	TaskCompleted = "task.completed"
	Created       = "created"
	InProgress    = "in_progress"
	Completed     = "completed"
)

type TaskEvent struct {
	Type     string    `json:"type"`
	TaskID   int64     `json:"task_id"`
	Status   string    `json:"status"`
	Deadline time.Time `json:"deadline"`
	Version  int64     `json:"version"`
}

func ConsumeEvents(ctx context.Context, broker, group string, handle func(context.Context, TaskEvent) error) {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{broker},
		Topic:       Topic,
		GroupID:     group,
		StartOffset: kafka.FirstOffset,
		MaxWait:     time.Second,
	})
	defer reader.Close()

	for ctx.Err() == nil {
		message, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("Kafka %s: чтение: %v", group, err)
				Pause(ctx, time.Second)
			}
			continue
		}
		var event TaskEvent
		if err := json.Unmarshal(message.Value, &event); err != nil {
			log.Printf("Kafka %s: неверный JSON: %v", group, err)
		} else if !validEvent(event) {
			log.Printf("Kafka %s: неизвестное или неполное событие", group)
		} else if !retryEvent(ctx, group, func() error { return handle(ctx, event) }) {
			return
		}

		if !retryEvent(ctx, group, func() error { return reader.CommitMessages(ctx, message) }) {
			return
		}
	}
}

func validEvent(event TaskEvent) bool {
	if event.TaskID <= 0 || event.Version <= 0 || event.Deadline.IsZero() {
		return false
	}
	switch event.Status {
	case Created, InProgress, Completed:
	default:
		return false
	}
	switch event.Type {
	case TaskCreated, TaskUpdated, TaskCompleted:
		return true
	default:
		return false
	}
}

func retryEvent(ctx context.Context, group string, action func() error) bool {
	for ctx.Err() == nil {
		err := action()
		if err == nil {
			return true
		}
		log.Printf("Kafka %s: повтор после ошибки: %v", group, err)
		Pause(ctx, time.Second)
	}
	return false
}
