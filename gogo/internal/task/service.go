package task

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type Task struct {
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	Status   string    `json:"status"`
	Deadline time.Time `json:"deadline"`
	Version  int64     `json:"-"`
}

type Changes struct {
	Title    *string    `json:"title"`
	Deadline *time.Time `json:"deadline"`
}

type taskStore interface {
	Create(context.Context, Task) (Task, error)
	Get(context.Context, int64) (Task, error)
	List(context.Context) ([]Task, error)
	Update(context.Context, Task, string) (Task, error)
}

type taskCache interface {
	Get(context.Context, int64) (Task, bool, error)
	Set(context.Context, Task) error
	Delete(context.Context, int64) error
}

var errBlocked = errors.New("Нельзя начать задачу. Предыдущая задача не выполнена.")

type Service struct {
	store        taskStore
	cache        taskCache
	dependencies pb.DependencyServiceClient
	cacheTTL     time.Duration

	mu             sync.Mutex
	skipCacheUntil time.Time
}

func NewService(store taskStore, cache taskCache, dependencies pb.DependencyServiceClient, ttl time.Duration) *Service {
	return &Service{store: store, cache: cache, dependencies: dependencies, cacheTTL: ttl}
}

func (s *Service) Create(ctx context.Context, title string, srok time.Time) (Task, error) {
	zadacha := Task{Title: title, Deadline: srok, Status: shared.Created}
	if err := validateTask(&zadacha); err != nil {
		return Task{}, err
	}
	return s.store.Create(ctx, zadacha)
}

func validateTask(zadacha *Task) error {
	title := strings.TrimSpace(zadacha.Title)
	if title == "" || utf8.RuneCountInString(title) > 200 || strings.ContainsRune(title, 0) {
		return fmt.Errorf("%w: в названии должно быть от 1 до 200 символов без нулевого символа", shared.ErrInvalid)
	}
	srok := zadacha.Deadline.UTC().Truncate(time.Microsecond)
	if srok.IsZero() || srok.Year() < 1 || srok.Year() > 9999 {
		return fmt.Errorf("%w: укажите дедлайн в формате RFC3339", shared.ErrInvalid)
	}
	zadacha.Title = title
	zadacha.Deadline = srok
	return nil
}

func (s *Service) Get(ctx context.Context, taskID int64) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.skipCacheUntil) {
		return s.store.Get(ctx, taskID)
	}
	zadacha, found, err := s.cache.Get(ctx, taskID)
	if err != nil {
		log.Printf("Чтение Redis: %v", err)
	} else if found {
		return zadacha, nil
	}
	zadacha, err = s.store.Get(ctx, taskID)
	if err != nil {
		return Task{}, err
	}
	if err := s.cache.Set(ctx, zadacha); err != nil {
		log.Printf("Запись Redis: %v", err)
	}
	return zadacha, nil
}

func (s *Service) List(ctx context.Context) ([]Task, error) {
	return s.store.List(ctx)
}

func (s *Service) Update(ctx context.Context, taskID int64, changes Changes) (Task, error) {
	if changes.Title == nil && changes.Deadline == nil {
		return Task{}, fmt.Errorf("%w: укажите title или deadline", shared.ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	zadacha, err := s.store.Get(ctx, taskID)
	if err != nil {
		return Task{}, err
	}
	if changes.Title != nil {
		zadacha.Title = *changes.Title
	}
	if changes.Deadline != nil {
		zadacha.Deadline = *changes.Deadline
	}
	if err := validateTask(&zadacha); err != nil {
		return Task{}, err
	}
	return s.saveAndClearCache(ctx, zadacha, shared.TaskUpdated)
}

func (s *Service) Start(ctx context.Context, taskID int64) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	zadacha, err := s.store.Get(ctx, taskID)
	if err != nil {
		return Task{}, err
	}
	if zadacha.Status != shared.Created {
		return Task{}, fmt.Errorf("%w: начать можно только новую задачу", shared.ErrConflict)
	}
	allowed, err := s.dependenciesAllowStart(ctx, taskID)
	if err != nil {
		return Task{}, err
	}
	if !allowed {
		return Task{}, errBlocked
	}
	zadacha.Status = shared.InProgress
	return s.saveAndClearCache(ctx, zadacha, shared.TaskUpdated)
}

func (s *Service) CanStart(ctx context.Context, taskID int64) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	zadacha, err := s.store.Get(ctx, taskID)
	if err != nil {
		return false, err
	}
	if zadacha.Status != shared.Created {
		return false, nil
	}
	return s.dependenciesAllowStart(ctx, taskID)
}

func (s *Service) dependenciesAllowStart(ctx context.Context, taskID int64) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, shared.RPCTimeout)
	defer cancel()
	reply, err := s.dependencies.CanStart(ctx, &pb.TaskRequest{TaskId: taskID})
	if err != nil {
		return false, shared.FromGRPC(err)
	}
	return reply.Allowed, nil
}

func (s *Service) Complete(ctx context.Context, taskID int64) (Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	zadacha, err := s.store.Get(ctx, taskID)
	if err != nil {
		return Task{}, err
	}
	if zadacha.Status != shared.InProgress {
		return Task{}, fmt.Errorf("%w: завершить можно только задачу в работе", shared.ErrConflict)
	}
	zadacha.Status = shared.Completed
	return s.saveAndClearCache(ctx, zadacha, shared.TaskCompleted)
}

func (s *Service) saveAndClearCache(ctx context.Context, zadacha Task, event string) (Task, error) {
	savedTask, err := s.store.Update(ctx, zadacha, event)
	cacheCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if cacheErr := s.cache.Delete(cacheCtx, zadacha.ID); cacheErr != nil {
		s.skipCacheUntil = time.Now().Add(s.cacheTTL)
		log.Printf("Удаление ключа Redis: %v", cacheErr)
	}
	return savedTask, err
}

func (s *Service) AddDependency(ctx context.Context, taskID, previousID int64) (*pb.DependencyReply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, shared.RPCTimeout)
	defer cancel()
	reply, err := s.dependencies.AddDependency(ctx, &pb.DependencyRequest{TaskId: taskID, DependsOnId: previousID})
	return reply, shared.FromGRPC(err)
}

func (s *Service) ListDependencies(ctx context.Context, taskID int64) ([]*pb.DependencyReply, error) {
	ctx, cancel := context.WithTimeout(ctx, shared.RPCTimeout)
	defer cancel()
	reply, err := s.dependencies.ListDependencies(ctx, &pb.TaskRequest{TaskId: taskID})
	if err != nil {
		return nil, shared.FromGRPC(err)
	}
	if reply.Dependencies == nil {
		return []*pb.DependencyReply{}, nil
	}
	return reply.Dependencies, nil
}
