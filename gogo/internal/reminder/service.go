package reminder

import (
	"context"
	"log"
	"time"

	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type TrackedTask struct {
	ID       int64
	Deadline time.Time
	Version  int64
}

type Reminder struct {
	ID        int64     `json:"id"`
	TaskID    int64     `json:"task_id"`
	Deadline  time.Time `json:"deadline"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type store interface {
	Overdue(context.Context, time.Time) ([]TrackedTask, error)
	Save(context.Context, TrackedTask, string) error
	List(context.Context) ([]Reminder, error)
}

type Service struct {
	reminders store
	tasks     pb.TaskServiceClient
}

func NewService(reminders store, tasks pb.TaskServiceClient) *Service {
	return &Service{reminders: reminders, tasks: tasks}
}

func (s *Service) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if err := s.CheckOverdue(ctx, now); err != nil {
				log.Printf("Поиск просроченных задач: %v", err)
			}
		}
	}
}

func (s *Service) CheckOverdue(ctx context.Context, now time.Time) error {
	zadachi, err := s.reminders.Overdue(ctx, now)
	if err != nil {
		return err
	}
	for _, zadacha := range zadachi {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.checkAndSaveReminder(ctx, zadacha); err != nil {
			log.Printf("Проверка задачи %d для напоминания: %v", zadacha.ID, err)
		}
	}
	return nil
}

func (s *Service) checkAndSaveReminder(ctx context.Context, trackedTask TrackedTask) error {
	rpcCtx, cancel := context.WithTimeout(ctx, shared.RPCTimeout)
	defer cancel()
	zadacha, err := s.tasks.GetTask(rpcCtx, &pb.TaskRequest{TaskId: trackedTask.ID})
	if err != nil {
		return shared.FromGRPC(err)
	}
	srok := zadacha.Deadline
	if zadacha.Status == shared.Completed || srok == nil || !srok.AsTime().Equal(trackedTask.Deadline) {
		return nil
	}
	return s.reminders.Save(ctx, trackedTask, "Задача просрочена: "+zadacha.Title)
}
