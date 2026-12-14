package task

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"studyflow/internal/shared"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

const taskColumns = "id, title, status, deadline, version"

func (s *Store) Get(ctx context.Context, taskID int64) (Task, error) {
	task, err := readTask(s.db.QueryRowContext(ctx, "SELECT "+taskColumns+" FROM tasks WHERE id = $1", taskID))
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, shared.ErrNotFound
	}
	return task, err
}

func (s *Store) List(ctx context.Context) ([]Task, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+taskColumns+" FROM tasks ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	zadachi := []Task{}
	for rows.Next() {
		zadacha, err := readTask(rows)
		if err != nil {
			return nil, err
		}
		zadachi = append(zadachi, zadacha)
	}
	return zadachi, rows.Err()
}

func (s *Store) Create(ctx context.Context, task Task) (Task, error) {
	query := "INSERT INTO tasks (title, deadline) VALUES ($1, $2) RETURNING " + taskColumns
	return s.saveTaskAndEvent(ctx, shared.TaskCreated, query, task.Title, task.Deadline)
}

func (s *Store) Update(ctx context.Context, task Task, event string) (Task, error) {
	query := `
		UPDATE tasks SET title = $2, status = $3, deadline = $4, version = version + 1
		WHERE id = $1 AND version = $5 RETURNING ` + taskColumns
	savedTask, err := s.saveTaskAndEvent(ctx, event, query, task.ID, task.Title, task.Status, task.Deadline, task.Version)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, shared.ErrConflict
	}
	return savedTask, err
}

func (s *Store) saveTaskAndEvent(ctx context.Context, event, query string, args ...any) (Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	task, err := readTask(tx.QueryRowContext(ctx, query, args...))
	if err != nil {
		return Task{}, err
	}
	payload, err := json.Marshal(shared.TaskEvent{
		Type: event, TaskID: task.ID, Status: task.Status, Deadline: task.Deadline, Version: task.Version,
	})
	if err != nil {
		return Task{}, err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO task_events (task_id, payload) VALUES ($1, $2)", task.ID, string(payload)); err != nil {
		return Task{}, err
	}
	return task, tx.Commit()
}

func readTask(row interface{ Scan(...any) error }) (Task, error) {
	var task Task
	err := row.Scan(&task.ID, &task.Title, &task.Status, &task.Deadline, &task.Version)
	task.Deadline = task.Deadline.UTC()
	return task, err
}
