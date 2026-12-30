package config

// Package config loads and validates application configuration
// from the repository's .env file.

import (
	"fmt"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config contains the configuration required by SEC ingestion.
type Config struct {
	SECUserAgent  string
	CompanyTicker string
	RawDataDir    string
	LookbackYears int
}

// Load reads the repository-level .env file and validates
// the required application settings.
func Load() (*Config, error) {
	if err := godotenv.Load("../../.env"); err != nil {
		return nil, fmt.Errorf("load .env: %w", err)
	}

	cfg := &Config{
		SECUserAgent:  os.Getenv("SEC_USER_AGENT"),
		CompanyTicker: os.Getenv("COMPANY_TICKER"),
		RawDataDir:    os.Getenv("RAW_DATA_DIR"),
		LookbackYears: 5,
	}

	if value := os.Getenv("SEC_LOOKBACK_YEARS"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 {
			return nil, fmt.Errorf(
				"SEC_LOOKBACK_YEARS must be a positive integer",
			)
		}
		cfg.LookbackYears = parsed
	}

	if cfg.SECUserAgent == "" {
		return nil, fmt.Errorf("SEC_USER_AGENT is required")
	}

	if cfg.CompanyTicker == "" {
		return nil, fmt.Errorf("COMPANY_TICKER is required")
	}

	if cfg.RawDataDir == "" {
		return nil, fmt.Errorf("RAW_DATA_DIR is required")
	}

	return cfg, nil
}
