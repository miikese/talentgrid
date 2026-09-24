package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// Config holds all app configuration loaded from environment variables.
type Config struct {
	Port        string
	DatabaseURL string
	JWTSecret   string
}

// Load reads a .env file (if present) and required environment variables.
// It fails fast if anything critical is missing — better to crash at
// startup than to run with a broken config.
func Load() (*Config, error) {
	// .env is optional in production (real env vars set by the host),
	// but convenient for local dev. Ignore the error if the file is absent.
	_ = godotenv.Load()

	cfg := &Config{
		Port:        getEnv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   os.Getenv("JWT_SECRET"),
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is not set")
	}
	if cfg.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET is not set")
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
