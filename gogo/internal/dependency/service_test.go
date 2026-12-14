package dependency

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type memoryStore map[int64][]int64

func (s memoryStore) List(_ context.Context, id int64) ([]int64, error) {
	return s[id], nil
}

func (s memoryStore) Add(_ context.Context, id, previousID int64) error {
	for _, previous := range s[id] {
		if previous == previousID {
			return shared.ErrConflict
		}
	}
	s[id] = append(s[id], previousID)
	return nil
}

type taskClient struct {
	statuses map[int64]string
	err      error
}

func (c *taskClient) GetTask(_ context.Context, r *pb.TaskRequest, _ ...grpc.CallOption) (*pb.TaskReply, error) {
	if c.err != nil {
		return nil, c.err
	}
	current, ok := c.statuses[r.TaskId]
	if !ok {
		return nil, status.Error(codes.NotFound, "нет задачи")
	}
	return &pb.TaskReply{Id: r.TaskId, Status: current}, nil
}

func TestAddAndReadDependency(t *testing.T) {
	client := &taskClient{statuses: map[int64]string{1: shared.Created, 2: shared.Created}}
	server := NewRPCServer(NewService(memoryStore{}, client))
	request := &pb.DependencyRequest{TaskId: 2, DependsOnId: 1}
	added, err := server.AddDependency(t.Context(), request)
	if err != nil || added.DependsOnId != 1 {
		t.Fatalf("добавление зависимости: %v, %v", added, err)
	}
	list, err := server.ListDependencies(t.Context(), &pb.TaskRequest{TaskId: 2})
	if err != nil || len(list.Dependencies) != 1 || list.Dependencies[0].DependsOnId != 1 {
		t.Fatalf("список зависимостей: %v, %v", list, err)
	}
	if _, err := server.AddDependency(t.Context(), request); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("ожидался запрет дубликата: %v", err)
	}
}

func TestRejectInvalidDependencies(t *testing.T) {
	client := &taskClient{statuses: map[int64]string{1: shared.Created, 2: shared.Created, 3: shared.Created, 4: shared.InProgress}}
	s := NewService(memoryStore{2: {1}, 3: {2}}, client)
	cases := []struct {
		name         string
		id, previous int64
		want         error
	}{
		{"та же задача", 1, 1, shared.ErrInvalid},
		{"неизвестный ID", 1, 99, shared.ErrNotFound},
		{"обратная связь", 1, 2, shared.ErrConflict},
		{"цикл через две связи", 1, 3, shared.ErrConflict},
		{"задача в работе", 4, 1, shared.ErrConflict},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if err := s.Add(t.Context(), test.id, test.previous); !errors.Is(err, test.want) {
				t.Fatalf("ожидалась %v, получена %v", test.want, err)
			}
		})
	}
}

func TestCanStartAfterPrerequisiteCompletes(t *testing.T) {
	client := &taskClient{statuses: map[int64]string{1: shared.InProgress, 2: shared.Created}}
	server := NewRPCServer(NewService(memoryStore{2: {1}}, client))
	for _, test := range []struct {
		id   int64
		want bool
	}{{1, true}, {2, false}} {
		reply, err := server.CanStart(t.Context(), &pb.TaskRequest{TaskId: test.id})
		if err != nil || reply.Allowed != test.want {
			t.Fatalf("CanStart(%d): %v, %v", test.id, reply, err)
		}
	}
	client.statuses[1] = shared.Completed
	reply, err := server.CanStart(t.Context(), &pb.TaskRequest{TaskId: 2})
	if err != nil || !reply.Allowed {
		t.Fatalf("ожидался разрешённый старт: %v, %v", reply, err)
	}
}

func TestCanStartWhenGRPCUnavailable(t *testing.T) {
	client := &taskClient{err: status.Error(codes.DeadlineExceeded, "таймаут")}
	server := NewRPCServer(NewService(memoryStore{}, client))
	if _, err := server.CanStart(t.Context(), &pb.TaskRequest{TaskId: 2}); status.Code(err) != codes.Unavailable {
		t.Fatalf("ожидалась ошибка доступности: %v", err)
	}
}

func TestLogTaskEvent(t *testing.T) {
	event := shared.TaskEvent{TaskID: 2, Type: shared.TaskCompleted, Status: shared.Completed, Version: 3}
	if err := logTaskEvent(t.Context(), event); err != nil {
		t.Fatal(err)
	}
}
