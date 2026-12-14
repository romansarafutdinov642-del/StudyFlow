package shared

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

var (
	ErrInvalid     = errors.New("неправильные данные")
	ErrNotFound    = errors.New("задача не найдена")
	ErrConflict    = errors.New("конфликт состояния")
	ErrUnavailable = errors.New("сервис временно недоступен")
)

func JSON(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(value)
}

func RouteNotFound(w http.ResponseWriter, _ *http.Request) {
	JSON(w, http.StatusNotFound, map[string]string{"error": "маршрут не найден"})
}

func ReadJSON(w http.ResponseWriter, r *http.Request, value any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return ErrInvalid
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return ErrInvalid
	}
	return nil
}

func HTTPError(w http.ResponseWriter, err error) {
	code, message := http.StatusInternalServerError, "внутренняя ошибка сервера"
	switch {
	case errors.Is(err, ErrInvalid):
		code, message = http.StatusBadRequest, err.Error()
	case errors.Is(err, ErrNotFound):
		code, message = http.StatusNotFound, err.Error()
	case errors.Is(err, ErrConflict):
		code, message = http.StatusConflict, err.Error()
	case errors.Is(err, ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		code, message = http.StatusServiceUnavailable, ErrUnavailable.Error()
	default:
		log.Printf("HTTP: %v", err)
	}
	JSON(w, code, map[string]string{"error": message})
}

func Health(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), RPCTimeout)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			HTTPError(w, ErrUnavailable)
			return
		}
		JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func AllowSwagger(next http.Handler, origin string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		if r.Header.Get("Origin") == origin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
