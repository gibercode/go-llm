package config

import (
	"errors"
	"os"
	"time"
)

type Config struct {
	Port          string
	GeminiAPIKey  string
	GeminiModel   string
	GeminiTimeout time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		Port:         getenv("PORT", "8080"),
		GeminiAPIKey: os.Getenv("GEMINI_API_KEY"),
		GeminiModel:  getenv("GEMINI_MODEL", "gemini-3.5-flash-lite"),
	}
	if cfg.GeminiAPIKey == "" {
		return cfg, errors.New("GEMINI_API_KEY is required")
	}
	timeout, err := time.ParseDuration(getenv("GEMINI_TIMEOUT", "30s"))
	if err != nil {
		return cfg, err
	}
	cfg.GeminiTimeout = timeout
	return cfg, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
