package shared

import (
	"errors"
	"testing"
	"time"
)

func TestValidTaskEvents(t *testing.T) {
	for _, test := range []struct {
		eventType string
		status    string
		version   int64
		valid     bool
	}{
		{TaskCreated, Created, 1, true},
		{TaskUpdated, InProgress, 2, true},
		{TaskCompleted, Completed, 3, true},
		{TaskUpdated, "unknown", 2, false},
		{"unknown", Completed, 3, false},
		{TaskUpdated, Created, 0, false},
	} {
		event := TaskEvent{Type: test.eventType, TaskID: 1, Status: test.status, Version: test.version, Deadline: time.Now()}
		if validEvent(event) != test.valid {
			t.Fatalf("неверный результат проверки события %+v", event)
		}
	}
}

func TestRetryEvent(t *testing.T) {
	calls := 0
	done := retryEvent(t.Context(), "test", func() error {
		calls++
		if calls == 1 {
			return errors.New("временная ошибка")
		}
		return nil
	})
	if !done || calls != 2 {
		t.Fatalf("ожидался один успешный повтор, всего попыток %d", calls)
	}
}
