package task

import (
	"errors"
	"net/http"
	"strconv"

	"studyflow/internal/shared"
)

func (s *Service) Handler(health http.HandlerFunc, origin string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("POST /tasks", s.createTask)
	mux.HandleFunc("GET /tasks", s.listTasks)
	mux.HandleFunc("GET /tasks/{id}", s.getTask)
	mux.HandleFunc("PATCH /tasks/{id}", s.updateTask)
	mux.HandleFunc("GET /tasks/{id}/can-start", s.canStartTask)
	mux.HandleFunc("POST /tasks/{id}/start", s.startTask)
	mux.HandleFunc("POST /tasks/{id}/complete", s.completeTask)
	mux.HandleFunc("POST /tasks/{id}/dependencies", s.addDependency)
	mux.HandleFunc("GET /tasks/{id}/dependencies", s.listDependencies)
	mux.HandleFunc("/", shared.RouteNotFound)
	return shared.AllowSwagger(mux, origin)
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	taskID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || taskID <= 0 {
		shared.HTTPError(w, shared.ErrInvalid)
		return 0, false
	}
	return taskID, true
}

func (s *Service) createTask(w http.ResponseWriter, r *http.Request) {
	var request Changes
	if err := shared.ReadJSON(w, r, &request); err != nil || request.Title == nil || request.Deadline == nil {
		shared.HTTPError(w, shared.ErrInvalid)
		return
	}
	zadacha, err := s.Create(r.Context(), *request.Title, *request.Deadline)
	reply(w, http.StatusCreated, zadacha, err)
}

func (s *Service) listTasks(w http.ResponseWriter, r *http.Request) {
	zadachi, err := s.List(r.Context())
	reply(w, http.StatusOK, zadachi, err)
}

func (s *Service) getTask(w http.ResponseWriter, r *http.Request) {
	if taskID, ok := parseID(w, r); ok {
		zadacha, err := s.Get(r.Context(), taskID)
		reply(w, http.StatusOK, zadacha, err)
	}
}

func (s *Service) updateTask(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseID(w, r)
	if !ok {
		return
	}
	var changes Changes
	if err := shared.ReadJSON(w, r, &changes); err != nil {
		shared.HTTPError(w, err)
		return
	}
	zadacha, err := s.Update(r.Context(), taskID, changes)
	reply(w, http.StatusOK, zadacha, err)
}

func (s *Service) startTask(w http.ResponseWriter, r *http.Request) {
	if taskID, ok := parseID(w, r); ok {
		zadacha, err := s.Start(r.Context(), taskID)
		reply(w, http.StatusOK, zadacha, err)
	}
}

func (s *Service) canStartTask(w http.ResponseWriter, r *http.Request) {
	if taskID, ok := parseID(w, r); ok {
		allowed, err := s.CanStart(r.Context(), taskID)
		reply(w, http.StatusOK, map[string]bool{"allowed": allowed}, err)
	}
}

func (s *Service) completeTask(w http.ResponseWriter, r *http.Request) {
	if taskID, ok := parseID(w, r); ok {
		zadacha, err := s.Complete(r.Context(), taskID)
		reply(w, http.StatusOK, zadacha, err)
	}
}

func (s *Service) addDependency(w http.ResponseWriter, r *http.Request) {
	taskID, ok := parseID(w, r)
	if !ok {
		return
	}
	var request struct {
		DependsOnID int64 `json:"depends_on_id"`
	}
	if err := shared.ReadJSON(w, r, &request); err != nil || request.DependsOnID <= 0 {
		shared.HTTPError(w, shared.ErrInvalid)
		return
	}
	zavisimost, err := s.AddDependency(r.Context(), taskID, request.DependsOnID)
	reply(w, http.StatusCreated, zavisimost, err)
}

func (s *Service) listDependencies(w http.ResponseWriter, r *http.Request) {
	if taskID, ok := parseID(w, r); ok {
		zavisimosti, err := s.ListDependencies(r.Context(), taskID)
		reply(w, http.StatusOK, zavisimosti, err)
	}
}

func reply(w http.ResponseWriter, code int, value any, err error) {
	switch {
	case errors.Is(err, errBlocked):
		shared.JSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case err != nil:
		shared.HTTPError(w, err)
	default:
		shared.JSON(w, code, value)
	}
}
