package config

import (
	"log"
	"os"
	"time"
)

func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func Duration(name string, fallback time.Duration) time.Duration {
	value := Env(name, fallback.String())
	duration, err := time.ParseDuration(value)
	if err != nil || duration <= 0 {
		log.Fatalf("%s должна быть положительным интервалом, например 5s", name)
	}
	return duration
}
