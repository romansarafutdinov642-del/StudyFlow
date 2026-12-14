package reminder

import (
	"context"
	"database/sql"
	"time"

	"studyflow/internal/shared"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) ApplyEvent(ctx context.Context, event shared.TaskEvent) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tracked_tasks (task_id, status, deadline, version) VALUES ($1, $2, $3, $4)
		ON CONFLICT (task_id) DO UPDATE SET
		    status = EXCLUDED.status, deadline = EXCLUDED.deadline, version = EXCLUDED.version
		WHERE tracked_tasks.version < EXCLUDED.version`, event.TaskID, event.Status, event.Deadline, event.Version)
	return err
}

func (s *Store) Overdue(ctx context.Context, now time.Time) ([]TrackedTask, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT task_id, deadline, version FROM tracked_tasks AS task
		WHERE status <> 'completed' AND deadline <= $1 AND NOT EXISTS (
		    SELECT 1 FROM reminders WHERE task_id = task.task_id AND deadline = task.deadline
		)
		ORDER BY task_id`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tasks := []TrackedTask{}
	for rows.Next() {
		var task TrackedTask
		if err := rows.Scan(&task.ID, &task.Deadline, &task.Version); err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, rows.Err()
}

func (s *Store) Save(ctx context.Context, task TrackedTask, message string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO reminders (task_id, deadline, message)
		SELECT task_id, deadline, $4 FROM tracked_tasks
		WHERE task_id = $1 AND deadline = $2 AND version = $3 AND status <> 'completed'
		ON CONFLICT (task_id, deadline) DO NOTHING`, task.ID, task.Deadline, task.Version, message)
	return err
}

func (s *Store) List(ctx context.Context) ([]Reminder, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, task_id, deadline, message, created_at FROM reminders ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reminders := []Reminder{}
	for rows.Next() {
		var reminder Reminder
		if err := rows.Scan(&reminder.ID, &reminder.TaskID, &reminder.Deadline, &reminder.Message, &reminder.CreatedAt); err != nil {
			return nil, err
		}
		reminder.Deadline = reminder.Deadline.UTC()
		reminder.CreatedAt = reminder.CreatedAt.UTC()
		reminders = append(reminders, reminder)
	}
	return reminders, rows.Err()
}
