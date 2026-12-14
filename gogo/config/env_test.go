package config

import (
	"testing"
	"time"
)

func TestDuration(t *testing.T) {
	t.Setenv("STUDYFLOW_TEST_INTERVAL", "")
	if Duration("STUDYFLOW_TEST_INTERVAL", time.Second) != time.Second {
		t.Fatal("ожидался интервал по умолчанию")
	}
	t.Setenv("STUDYFLOW_TEST_INTERVAL", "5s")
	if Duration("STUDYFLOW_TEST_INTERVAL", time.Second) != 5*time.Second {
		t.Fatal("ожидался интервал из окружения")
	}
}
