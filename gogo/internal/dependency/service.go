package dependency

import (
	"context"
	"fmt"
	"log"
	"sync"

	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type store interface {
	List(context.Context, int64) ([]int64, error)
	Add(context.Context, int64, int64) error
}

type Service struct {
	dependencies store
	tasks        pb.TaskServiceClient
	mu           sync.Mutex
}

func NewService(dependencies store, tasks pb.TaskServiceClient) *Service {
	return &Service{dependencies: dependencies, tasks: tasks}
}

func (s *Service) Add(ctx context.Context, taskID, previousID int64) error {
	if taskID <= 0 || previousID <= 0 || taskID == previousID {
		return fmt.Errorf("%w: нужны ID двух разных задач", shared.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	zadacha, err := s.getTask(ctx, taskID)
	if err != nil {
		return err
	}
	if zadacha.Status != shared.Created {
		return fmt.Errorf("%w: зависимости можно добавить только к новой задаче", shared.ErrConflict)
	}
	if _, err := s.getTask(ctx, previousID); err != nil {
		return err
	}
	createsCycle, err := s.wouldCreateCycle(ctx, taskID, previousID)
	if err != nil {
		return err
	}
	if createsCycle {
		return fmt.Errorf("%w: зависимость образует цикл", shared.ErrConflict)
	}
	return s.dependencies.Add(ctx, taskID, previousID)
}

func (s *Service) wouldCreateCycle(ctx context.Context, taskID, previousID int64) (bool, error) {
	toCheck := []int64{previousID}
	checked := make(map[int64]bool)
	for len(toCheck) > 0 {
		currentID := toCheck[0]
		toCheck = toCheck[1:]
		if currentID == taskID {
			return true, nil
		}
		if checked[currentID] {
			continue
		}
		checked[currentID] = true
		zavisimosti, err := s.dependencies.List(ctx, currentID)
		if err != nil {
			return false, err
		}
		toCheck = append(toCheck, zavisimosti...)
	}
	return false, nil
}

func (s *Service) List(ctx context.Context, taskID int64) ([]int64, error) {
	if _, err := s.getTask(ctx, taskID); err != nil {
		return nil, err
	}
	return s.dependencies.List(ctx, taskID)
}

func (s *Service) CanStart(ctx context.Context, taskID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previousIDs, err := s.List(ctx, taskID)
	if err != nil {
		return false, err
	}
	for _, previousID := range previousIDs {
		previousTask, err := s.getTask(ctx, previousID)
		if err != nil {
			return false, err
		}
		if previousTask.Status != shared.Completed {
			log.Printf("gRPC CanStart(%d): false; GetTask(%d) вернул %s", taskID, previousID, previousTask.Status)
			return false, nil
		}
	}
	log.Printf("gRPC CanStart(%d): true", taskID)
	return true, nil
}

func (s *Service) getTask(ctx context.Context, taskID int64) (*pb.TaskReply, error) {
	if taskID <= 0 {
		return nil, shared.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, shared.RPCTimeout)
	defer cancel()
	task, err := s.tasks.GetTask(ctx, &pb.TaskRequest{TaskId: taskID})
	return task, shared.FromGRPC(err)
}
