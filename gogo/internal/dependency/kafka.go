package dependency

import (
	"context"
	"log"

	"studyflow/internal/shared"
)

func ConsumeTasks(ctx context.Context, broker string) {
	shared.ConsumeEvents(ctx, broker, "dependency-service", logTaskEvent)
}

func logTaskEvent(_ context.Context, event shared.TaskEvent) error {
	log.Printf("Kafka %s: задача %d, статус %s, версия %d", event.Type, event.TaskID, event.Status, event.Version)
	return nil
}
