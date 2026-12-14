package reminder

import (
	"net/http"

	"studyflow/internal/shared"
)

func (s *Service) Handler(health http.HandlerFunc, origin string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /reminders", s.listReminders)
	mux.HandleFunc("/", shared.RouteNotFound)
	return shared.AllowSwagger(mux, origin)
}

func (s *Service) listReminders(w http.ResponseWriter, r *http.Request) {
	napominaniya, err := s.reminders.List(r.Context())
	if err != nil {
		shared.HTTPError(w, err)
		return
	}
	shared.JSON(w, http.StatusOK, napominaniya)
}
