// Package config loads the API's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

// Environments the app knows about.
const (
	EnvLocal = "local"
	EnvProd  = "prod"
)

// Config holds every setting the API reads at startup.
type Config struct {
	// Env is "local" or "prod".
	Env string
	// HTTPAddr is the address the server listens on, for example ":8080".
	HTTPAddr string
	// DatabaseURL is the Postgres connection string.
	DatabaseURL string
	// AppOrigin is the web app's origin. Non GET requests must send it as
	// their Origin header.
	AppOrigin string
	// OriginVerifySecret, when set, must arrive in the X-Origin-Verify header
	// of every /api request. CloudFront adds it in prod.
	OriginVerifySecret string
	// LogLevel is the minimum level that gets logged.
	LogLevel slog.Level
}

// IsProd reports whether the app runs in production.
func (c Config) IsProd() bool { return c.Env == EnvProd }

// Load reads the config through getenv (os.Getenv in main, a map in tests).
// It reports every problem at once: all missing required vars and all
// invalid values.
func Load(getenv func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	cfg := Config{
		Env:                get("APP_ENV", EnvLocal),
		HTTPAddr:           get("HTTP_ADDR", ":8080"),
		DatabaseURL:        get("DATABASE_URL", ""),
		AppOrigin:          strings.TrimSuffix(get("APP_ORIGIN", "http://localhost:5173"), "/"),
		OriginVerifySecret: get("ORIGIN_VERIFY_SECRET", ""),
	}

	var missing, invalid []string
	if cfg.DatabaseURL == "" {
		missing = append(missing, "DATABASE_URL")
	}
	// In prod the localhost default origin would block every write, and an
	// empty secret would silently let anyone skip CloudFront. Refuse both.
	if cfg.IsProd() {
		if strings.TrimSpace(getenv("APP_ORIGIN")) == "" {
			missing = append(missing, "APP_ORIGIN (required when APP_ENV=prod)")
		}
		if cfg.OriginVerifySecret == "" {
			missing = append(missing, "ORIGIN_VERIFY_SECRET (required when APP_ENV=prod)")
		}
	}
	if cfg.Env != EnvLocal && cfg.Env != EnvProd {
		invalid = append(invalid, fmt.Sprintf("APP_ENV must be %q or %q, got %q", EnvLocal, EnvProd, cfg.Env))
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		invalid = append(invalid, fmt.Sprintf("LOG_LEVEL must be debug, info, warn or error, got %q", getenv("LOG_LEVEL")))
	}

	var problems []string
	if len(missing) > 0 {
		problems = append(problems, "missing required env vars: "+strings.Join(missing, ", "))
	}
	problems = append(problems, invalid...)
	if len(problems) > 0 {
		return Config{}, errors.New("config: " + strings.Join(problems, "; "))
	}
	return cfg, nil
}
