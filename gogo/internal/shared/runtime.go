package shared

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"time"

	_ "github.com/lib/pq"

	"studyflow/config"
)

func OpenDB(ctx context.Context, database, user, password string) (*sql.DB, error) {
	address := url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, password),
		Host:   config.Env("POSTGRES_ADDR", "postgres:5432"),
		Path:   database,
	}
	query := address.Query()
	query.Set("sslmode", "disable")
	query.Set("connect_timeout", "3")
	address.RawQuery = query.Encode()

	db, err := sql.Open("postgres", address.String())
	if err != nil {
		return nil, err
	}
	for range 20 {
		pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		err = db.PingContext(pingCtx)
		cancel()
		if err == nil {
			return db, nil
		}
		log.Printf("Ожидаем PostgreSQL (%s): %v", database, err)
		if !Pause(ctx, time.Second) {
			break
		}
	}
	_ = db.Close()
	return nil, fmt.Errorf("подключение к %s: %w", database, err)
}

func Pause(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func ServeHTTP(ctx context.Context, address string, handler http.Handler) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("HTTP слушает %s", address)
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		err = <-done
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
