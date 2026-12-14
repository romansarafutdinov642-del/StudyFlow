package reminder

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type memoryStore struct {
	candidates []TrackedTask
	saved      []Reminder
	err        error
}

func (s *memoryStore) Overdue(_ context.Context, now time.Time) ([]TrackedTask, error) {
	var candidates []TrackedTask
	for _, task := range s.candidates {
		if !task.Deadline.After(now) {
			candidates = append(candidates, task)
		}
	}
	return candidates, s.err
}

func (s *memoryStore) Save(_ context.Context, task TrackedTask, message string) error {
	s.saved = append(s.saved, Reminder{TaskID: task.ID, Deadline: task.Deadline, Message: message})
	return s.err
}

func (s *memoryStore) List(_ context.Context) ([]Reminder, error) {
	return s.saved, s.err
}

type taskClient struct {
	task *pb.TaskReply
	err  error
}

func (c *taskClient) GetTask(_ context.Context, _ *pb.TaskRequest, _ ...grpc.CallOption) (*pb.TaskReply, error) {
	return c.task, c.err
}

func TestCreatesReminderOnlyForCurrentOverdueTask(t *testing.T) {
	now := time.Date(2027, time.January, 15, 15, 0, 0, 0, time.UTC)
	deadline := now.Add(-time.Hour)
	for _, test := range []struct {
		name        string
		status      string
		actual      time.Time
		candidate   time.Time
		wantMessage string
	}{
		{"просроченная задача", shared.InProgress, deadline, deadline, "Задача просрочена: Купить материалы"},
		{"уже выполнена", shared.Completed, deadline, deadline, ""},
		{"дедлайн изменился", shared.Created, now.Add(time.Hour), deadline, ""},
		{"дедлайн впереди", shared.Created, now.Add(time.Hour), now.Add(time.Hour), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			store := &memoryStore{candidates: []TrackedTask{{ID: 2, Deadline: test.candidate, Version: 1}}}
			client := &taskClient{task: &pb.TaskReply{Title: "Купить материалы", Status: test.status, Deadline: timestamppb.New(test.actual)}}
			if err := NewService(store, client).CheckOverdue(t.Context(), now); err != nil {
				t.Fatal(err)
			}
			if test.wantMessage == "" {
				if len(store.saved) != 0 {
					t.Fatal("напоминание не должно создаваться")
				}
			} else if len(store.saved) != 1 || store.saved[0].TaskID != 2 || store.saved[0].Message != test.wantMessage {
				t.Fatalf("ожидалось напоминание: %+v", store.saved)
			}
		})
	}
}

func TestReminderWhenTaskServiceUnavailable(t *testing.T) {
	task := TrackedTask{ID: 2, Deadline: time.Now().Add(-time.Hour)}
	store := &memoryStore{candidates: []TrackedTask{task}}
	client := &taskClient{err: status.Error(codes.Unavailable, "offline")}
	s := NewService(store, client)
	if err := s.checkAndSaveReminder(t.Context(), task); !errors.Is(err, shared.ErrUnavailable) {
		t.Fatalf("ожидалась ошибка gRPC: %v", err)
	}
	if err := s.CheckOverdue(t.Context(), time.Now()); err != nil || len(store.saved) != 0 {
		t.Fatalf("при ошибке gRPC ничего не сохраняем: %v, %v", store.saved, err)
	}
	store.err = errors.New("database offline")
	if err := s.CheckOverdue(t.Context(), time.Now()); !errors.Is(err, store.err) {
		t.Fatalf("ожидалась ошибка БД: %v", err)
	}
}

func TestReminderRoutes(t *testing.T) {
	store := &memoryStore{saved: []Reminder{{TaskID: 2, Message: "Задача просрочена"}}}
	s := NewService(store, &taskClient{})
	handler := s.Handler(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}, "http://localhost:8082")
	for _, test := range []struct {
		path string
		code int
		body string
	}{
		{"/reminders", 200, "Задача просрочена"},
		{"/missing", 404, "маршрут не найден"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, test.path, nil))
		if w.Code != test.code || !strings.Contains(w.Body.String(), test.body) {
			t.Fatalf("%s: %d %s", test.path, w.Code, w.Body)
		}
	}
	store.err = errors.New("database offline")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/reminders", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("ожидался 500: %d %s", w.Code, w.Body)
	}
}
