package config

// Package config loads and validates application configuration
// from the repository's .env file.

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// Config contains the configuration required by SEC ingestion.
type Config struct {
	SECUserAgent string
}

// Load reads the repository-level .env file and validates
// the required application settings.
func Load() (*Config, error) {
	if err := godotenv.Load("../../.env"); err != nil {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	userAgent := os.Getenv("SEC_USER_AGENT")
	if userAgent == "" {
		return nil, fmt.Errorf("SEC_USER_AGENT is required")
	}

	return &Config{
		SECUserAgent: userAgent,
	}, nil
}
