package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"gopkg.in/yaml.v3"
)

// Config contains the application-wide configuration.
type Config struct {
	SECUserAgent  string
	RawDataDir    string
	LookbackYears int
	Companies     []Company
}

// Company represents a company configured for SEC ingestion.
type Company struct {
	Ticker string `yaml:"ticker"`
	Name   string `yaml:"name"`
}

// Load reads environment variables and the company configuration file.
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
	if cfg.RawDataDir == "" {
		return nil, fmt.Errorf("RAW_DATA_DIR is required")
	}

	// Resolve relative paths from the repository root.
	repoRoot := filepath.Dir(envPath)

	if !filepath.IsAbs(cfg.RawDataDir) {
		cfg.RawDataDir = filepath.Join(repoRoot, cfg.RawDataDir)
	}

	// Load the company list.
	companiesPath := filepath.Join(repoRoot, "config", "companies.yaml")

	data, err := os.ReadFile(companiesPath)
	if err != nil {
		return nil, fmt.Errorf("read companies configuration: %w", err)
	}

	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse companies configuration: %w", err)
	}

	// Validate the configured companies.
	if len(cfg.Companies) == 0 {
		return nil, fmt.Errorf("no companies configured")
	}

	seen := make(map[string]bool)

	for i := range cfg.Companies {
		cfg.Companies[i].Ticker = strings.ToUpper(
			strings.TrimSpace(cfg.Companies[i].Ticker),
		)

		if cfg.Companies[i].Ticker == "" {
			return nil, fmt.Errorf("company at index %d has no ticker", i)
		}

		if seen[cfg.Companies[i].Ticker] {
			return nil, fmt.Errorf(
				"duplicate company ticker: %s",
				cfg.Companies[i].Ticker,
			)
		}

		seen[cfg.Companies[i].Ticker] = true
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
