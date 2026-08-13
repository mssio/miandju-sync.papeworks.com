package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseHost          string
	DatabaseUsername      string
	DatabasePassword      string
	DatabaseName          string
	GoogleSheetsSecret    string
	GoogleSheetsWebhookURL string
}

func LoadFromFile(path string) (*Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer f.Close()

	env := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		env[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	cfg := &Config{
		DatabaseHost:           env["DATABASE_HOST"],
		DatabaseUsername:       env["DATABASE_USERNAME"],
		DatabasePassword:       env["DATABASE_PASSWORD"],
		DatabaseName:           env["DATABASE_NAME"],
		GoogleSheetsSecret:     env["GOOGLE_SHEETS_SECRET"],
		GoogleSheetsWebhookURL: env["GOOGLE_SHEETS_WEBHOOK_URL"],
	}

	var missing []string
	if cfg.DatabaseHost == "" {
		missing = append(missing, "DATABASE_HOST")
	}
	if cfg.DatabaseUsername == "" {
		missing = append(missing, "DATABASE_USERNAME")
	}
	if cfg.DatabasePassword == "" {
		missing = append(missing, "DATABASE_PASSWORD")
	}
	if cfg.DatabaseName == "" {
		missing = append(missing, "DATABASE_NAME")
	}
	if cfg.GoogleSheetsSecret == "" {
		missing = append(missing, "GOOGLE_SHEETS_SECRET")
	}
	if cfg.GoogleSheetsWebhookURL == "" {
		missing = append(missing, "GOOGLE_SHEETS_WEBHOOK_URL")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required config keys: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}
