package dependency

import (
	"context"
	"database/sql"

	"studyflow/internal/shared"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

func (s *Store) List(ctx context.Context, taskID int64) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT depends_on_id FROM dependencies WHERE task_id = $1 ORDER BY depends_on_id", taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	previousIDs := []int64{}
	for rows.Next() {
		var previousID int64
		if err := rows.Scan(&previousID); err != nil {
			return nil, err
		}
		previousIDs = append(previousIDs, previousID)
	}
	return previousIDs, rows.Err()
}

func (s *Store) Add(ctx context.Context, taskID, previousID int64) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO dependencies (task_id, depends_on_id) VALUES ($1, $2)
		ON CONFLICT DO NOTHING`, taskID, previousID)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return shared.ErrConflict
	}
	return err
}
