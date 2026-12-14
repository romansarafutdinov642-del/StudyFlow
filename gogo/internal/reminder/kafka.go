package reminder

import (
	"context"
	"time"

	"studyflow/internal/shared"
)

func (s *Store) ConsumeTasks(ctx context.Context, broker string) {
	shared.ConsumeEvents(ctx, broker, "reminder-service", func(ctx context.Context, event shared.TaskEvent) error {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		return s.ApplyEvent(ctx, event)
	})
}
