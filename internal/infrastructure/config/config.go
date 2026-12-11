// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"os"
	"strings"
)

const (
	defaultHTTPAddr   = ":8080"
	defaultSQLitePath = "./data/family.db"
	defaultLogLevel   = "info"
	defaultEnv        = "development"
)

// Config holds the runtime configuration of the service.
type Config struct {
	Env        string
	HTTPAddr   string
	SQLitePath string
	LogLevel   string
}

// Load reads configuration from the environment and applies defaults.
func Load() (Config, error) {
	cfg := Config{
		Env:        getEnv("APP_ENV", defaultEnv),
		HTTPAddr:   getEnv("HTTP_ADDR", defaultHTTPAddr),
		SQLitePath: getEnv("SQLITE_PATH", defaultSQLitePath),
		LogLevel:   getEnv("LOG_LEVEL", defaultLogLevel),
	}

	if strings.TrimSpace(cfg.HTTPAddr) == "" {
		return Config{}, errors.New("HTTP_ADDR must not be empty")
	}
	if strings.TrimSpace(cfg.SQLitePath) == "" {
		return Config{}, errors.New("SQLITE_PATH must not be empty")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}
