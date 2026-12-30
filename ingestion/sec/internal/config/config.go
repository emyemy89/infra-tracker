package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	SECUserAgent  string
	CompanyTicker string
	RawDataDir    string
	LookbackYears int
}

func Load() (*Config, error) {
	envPath, err := findEnvFile()
	if err != nil {
		return nil, err
	}

	if err := godotenv.Load(envPath); err != nil {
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
			return nil, fmt.Errorf("invalid SEC_LOOKBACK_YEARS: %q", value)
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

	// Resolve relative data paths from the repository root.
	if !filepath.IsAbs(cfg.RawDataDir) {
		cfg.RawDataDir = filepath.Join(filepath.Dir(envPath), cfg.RawDataDir)
	}

	return cfg, nil
}

func findEnvFile() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("get working directory: %w", err)
	}

	for {
		candidate := filepath.Join(dir, ".env")

		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("check .env: %w", err)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return "", fmt.Errorf(".env not found in working directory or parent directories")
}
