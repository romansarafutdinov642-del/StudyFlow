package task

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTaskRoutes(t *testing.T) {
	client := &dependencyClient{}
	s, _, _ := newTestService(client)
	handler := s.Handler(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}, "http://localhost:8082")

	request := func(method, path, body string, want int, content string) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		if w.Code != want || !strings.Contains(w.Body.String(), content) {
			t.Fatalf("%s %s: получен %d с %s, ожидался %d с %s", method, path, w.Code, w.Body, want, content)
		}
	}

	request("GET", "/tasks", "", 200, "[]")
	request("POST", "/tasks", `{"title":"Первая","deadline":"2035-01-15T15:00:00Z"}`, 201, `"id":1`)
	request("POST", "/tasks", `{"title":"Вторая","deadline":"2035-01-15T15:00:00Z"}`, 201, `"id":2`)
	request("GET", "/tasks/2", "", 200, `"title":"Вторая"`)
	request("PATCH", "/tasks/2", `{"title":"Ремонт"}`, 200, `"title":"Ремонт"`)
	request("POST", "/tasks/2/dependencies", `{"depends_on_id":1}`, 201, `"depends_on_id":1`)
	request("GET", "/tasks/2/dependencies", "", 200, `"depends_on_id":1`)
	request("GET", "/tasks/2/can-start", "", 200, `"allowed":false`)
	request("POST", "/tasks/2/start", "", 409, "Предыдущая задача не выполнена")
	request("GET", "/tasks/2", "", 200, `"status":"created"`)
	client.allowed = true
	request("GET", "/tasks/2/can-start", "", 200, `"allowed":true`)
	request("POST", "/tasks/2/start", "", 200, "in_progress")
	request("GET", "/tasks/2/can-start", "", 200, `"allowed":false`)
	request("POST", "/tasks/2/complete", "", 200, "completed")
	request("GET", "/tasks/3", "", 404, "задача не найдена")
	request("GET", "/tasks/invalid", "", 400, "неправильные данные")
	request("POST", "/tasks", "{}", 400, "неправильные данные")
	request("PATCH", "/tasks/1", `{"status":"completed"}`, 400, "неправильные данные")
	request("POST", "/tasks/1/dependencies", `{"depends_on_id":0}`, 400, "неправильные данные")
	request("GET", "/missing", "", 404, "маршрут не найден")
	client.err = status.Error(codes.Unavailable, "offline")
	request("POST", "/tasks/1/start", "", 503, "недоступен")
	request("GET", "/tasks/1/dependencies", "", 503, "недоступен")
}
