package task

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type memoryStore struct {
	tasks map[int64]Task
	event string
}

func (s *memoryStore) Create(_ context.Context, task Task) (Task, error) {
	task.ID = int64(len(s.tasks) + 1)
	task.Version = 1
	s.tasks[task.ID] = task
	return task, nil
}

func (s *memoryStore) Get(_ context.Context, id int64) (Task, error) {
	task, found := s.tasks[id]
	if !found {
		return Task{}, shared.ErrNotFound
	}
	return task, nil
}

func (s *memoryStore) List(_ context.Context) ([]Task, error) {
	tasks := []Task{}
	for _, task := range s.tasks {
		tasks = append(tasks, task)
	}
	return tasks, nil
}

func (s *memoryStore) Update(_ context.Context, task Task, event string) (Task, error) {
	task.Version++
	s.tasks[task.ID], s.event = task, event
	return task, nil
}

type memoryCache struct {
	tasks     map[int64]Task
	deleteErr error
}

func (c *memoryCache) Get(_ context.Context, id int64) (Task, bool, error) {
	task, ok := c.tasks[id]
	return task, ok, nil
}

func (c *memoryCache) Set(_ context.Context, task Task) error {
	c.tasks[task.ID] = task
	return nil
}

func (c *memoryCache) Delete(_ context.Context, id int64) error {
	if c.deleteErr != nil {
		return c.deleteErr
	}
	delete(c.tasks, id)
	return nil
}

type dependencyClient struct {
	allowed bool
	err     error
	added   *pb.DependencyReply
}

func (d *dependencyClient) CanStart(_ context.Context, _ *pb.TaskRequest, _ ...grpc.CallOption) (*pb.CanStartReply, error) {
	return &pb.CanStartReply{Allowed: d.allowed}, d.err
}

func (d *dependencyClient) AddDependency(_ context.Context, request *pb.DependencyRequest, _ ...grpc.CallOption) (*pb.DependencyReply, error) {
	if d.err != nil {
		return nil, d.err
	}
	d.added = &pb.DependencyReply{TaskId: request.TaskId, DependsOnId: request.DependsOnId}
	return d.added, nil
}

func (d *dependencyClient) ListDependencies(_ context.Context, _ *pb.TaskRequest, _ ...grpc.CallOption) (*pb.DependenciesReply, error) {
	reply := &pb.DependenciesReply{}
	if d.added != nil {
		reply.Dependencies = append(reply.Dependencies, d.added)
	}
	return reply, d.err
}

func newTestService(client *dependencyClient) (*Service, *memoryStore, *memoryCache) {
	store := &memoryStore{tasks: make(map[int64]Task)}
	cache := &memoryCache{tasks: make(map[int64]Task)}
	return NewService(store, cache, client, time.Minute), store, cache
}

var deadline = time.Date(2035, time.January, 15, 15, 0, 0, 0, time.UTC)

func createTask(t *testing.T, s *Service) Task {
	t.Helper()
	task, err := s.Create(t.Context(), " Материалы ", deadline)
	if err != nil || task.ID == 0 || task.Status != shared.Created || task.Title != "Материалы" {
		t.Fatalf("создание: %+v, %v", task, err)
	}
	return task
}

func TestCreateValidation(t *testing.T) {
	s, _, _ := newTestService(&dependencyClient{})
	createTask(t, s)
	for _, title := range []string{" ", "a\x00b", strings.Repeat("а", 201)} {
		if _, err := s.Create(t.Context(), title, deadline); !errors.Is(err, shared.ErrInvalid) {
			t.Fatalf("неверное название принято: %q, %v", title, err)
		}
	}
	if _, err := s.Create(t.Context(), "Задача", time.Time{}); !errors.Is(err, shared.ErrInvalid) {
		t.Fatalf("пустой дедлайн принят: %v", err)
	}
}

func TestUpdateAndCache(t *testing.T) {
	s, store, cache := newTestService(&dependencyClient{})
	original := createTask(t, s)
	task, err := s.Get(t.Context(), original.ID)
	if _, cached := cache.tasks[task.ID]; err != nil || !cached {
		t.Fatalf("задача не попала в кэш: %v", err)
	}
	task, err = s.Get(t.Context(), original.ID)
	if err != nil || task.Title != original.Title {
		t.Fatalf("чтение из кэша: %+v, %v", task, err)
	}
	title := "Новые материалы"
	newDeadline := deadline.Add(time.Hour)
	task, err = s.Update(t.Context(), original.ID, Changes{Title: &title, Deadline: &newDeadline})
	if err != nil || task.Title != title || !task.Deadline.Equal(newDeadline) || store.event != shared.TaskUpdated {
		t.Fatalf("изменение: %+v, %v", task, err)
	}
	if _, cached := cache.tasks[task.ID]; cached {
		t.Fatal("старый кэш сохранился после изменения")
	}
	if _, err := s.Update(t.Context(), task.ID, Changes{}); !errors.Is(err, shared.ErrInvalid) {
		t.Fatalf("пустое изменение принято: %v", err)
	}
}

func TestReadAfterCacheFailure(t *testing.T) {
	s, _, cache := newTestService(&dependencyClient{})
	task := createTask(t, s)
	if _, err := s.Get(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	cache.deleteErr = errors.New("Redis offline")
	title := "Свежие данные"
	if _, err := s.Update(t.Context(), task.ID, Changes{Title: &title}); err != nil {
		t.Fatal(err)
	}
	fresh, err := s.Get(t.Context(), task.ID)
	if err != nil || fresh.Title != title {
		t.Fatalf("после сбоя ожидались данные из БД: %+v, %v", fresh, err)
	}
}

func TestStartAndComplete(t *testing.T) {
	client := &dependencyClient{}
	s, store, _ := newTestService(client)
	original := createTask(t, s)
	if _, err := s.Complete(t.Context(), original.ID); !errors.Is(err, shared.ErrConflict) {
		t.Fatalf("новая задача не должна завершаться: %v", err)
	}
	if _, err := s.Start(t.Context(), original.ID); !errors.Is(err, errBlocked) {
		t.Fatalf("не выполнена зависимость: %v", err)
	}
	if store.tasks[original.ID].Status != shared.Created {
		t.Fatal("заблокированный старт изменил статус")
	}
	client.allowed = true
	task, err := s.Start(t.Context(), original.ID)
	if err != nil || task.Status != shared.InProgress {
		t.Fatalf("старт: %+v, %v", task, err)
	}
	if _, err := s.Start(t.Context(), task.ID); !errors.Is(err, shared.ErrConflict) {
		t.Fatalf("повторный старт: %v", err)
	}
	task, err = s.Complete(t.Context(), task.ID)
	if err != nil || task.Status != shared.Completed || store.event != shared.TaskCompleted {
		t.Fatalf("завершение: %+v, %v", task, err)
	}
}

func TestStartWhenGRPCUnavailable(t *testing.T) {
	s, store, _ := newTestService(&dependencyClient{err: status.Error(codes.Unavailable, "dependency offline")})
	task := createTask(t, s)
	if _, err := s.Start(t.Context(), task.ID); !errors.Is(err, shared.ErrUnavailable) {
		t.Fatalf("ожидалась ошибка доступности: %v", err)
	}
	if store.tasks[task.ID].Status != shared.Created {
		t.Fatal("ошибка gRPC изменила статус")
	}
}

func TestGetTaskRPCReadsCurrentStatus(t *testing.T) {
	s, store, cache := newTestService(&dependencyClient{})
	task := createTask(t, s)
	cache.tasks[task.ID] = task
	task.Status = shared.Completed
	store.tasks[task.ID] = task
	server := NewRPCServer(s)
	reply, err := server.GetTask(t.Context(), &pb.TaskRequest{TaskId: task.ID})
	if err != nil || reply.Status != shared.Completed || !reply.Deadline.AsTime().Equal(deadline) {
		t.Fatalf("gRPC должен вернуть данные из БД: %v, %v", reply, err)
	}
	if _, err := server.GetTask(t.Context(), &pb.TaskRequest{TaskId: 99}); status.Code(err) != codes.NotFound {
		t.Fatalf("ожидался NotFound: %v", err)
	}
	if _, err := server.GetTask(t.Context(), &pb.TaskRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("ожидался InvalidArgument: %v", err)
	}
}
