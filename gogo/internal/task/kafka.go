package task

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/segmentio/kafka-go"

	"studyflow/internal/shared"
)

func (s *Store) PublishEvents(ctx context.Context, broker string) {
	writer := &kafka.Writer{
		Addr: kafka.TCP(broker), Topic: shared.Topic, Balancer: &kafka.Hash{},
		RequiredAcks: kafka.RequireAll, AllowAutoTopicCreation: true,
		BatchTimeout: 10 * time.Millisecond, WriteTimeout: 3 * time.Second, MaxAttempts: 3,
	}
	defer writer.Close()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for ctx.Err() == nil {
				sent, err := s.publishNext(ctx, writer)
				if err != nil {
					log.Printf("Отправка Kafka: %v", err)
					break
				}
				if !sent {
					break
				}
			}
		}
	}
}

func (s *Store) publishNext(ctx context.Context, writer *kafka.Writer) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var eventID, zadachaID int64
	var payload []byte
	err := s.db.QueryRowContext(ctx, "SELECT id, task_id, payload FROM task_events ORDER BY id LIMIT 1").
		Scan(&eventID, &zadachaID, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	message := kafka.Message{Key: []byte(strconv.FormatInt(zadachaID, 10)), Value: payload}
	if err := writer.WriteMessages(ctx, message); err != nil {
		return false, err
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM task_events WHERE id = $1", eventID); err != nil {
		return false, err
	}
	log.Printf("Kafka %s: %s", shared.Topic, payload)
	return true, nil
}
