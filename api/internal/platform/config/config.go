// Package config loads the API's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	// Embeds the time zone database, so APP_TIMEZONE loads even on an image
	// without /usr/share/zoneinfo.
	_ "time/tzdata"
)

// DefaultTimezone is APP_TIMEZONE when it is not set.
const DefaultTimezone = "America/Chicago"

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
	// DB says how to reach Postgres.
	DB DB
	// AppOrigin is the web app's origin. Non GET requests must send it as
	// their Origin header.
	AppOrigin string
	// OriginVerifySecret, when set, must arrive in the X-Origin-Verify header
	// of every /api request. CloudFront adds it in prod.
	OriginVerifySecret string
	// LogLevel is the minimum level that gets logged.
	LogLevel slog.Level
	// Location is APP_TIMEZONE. "Today" anywhere in the API is today here.
	Location *time.Location
}

// IsProd reports whether the app runs in production.
func (c Config) IsProd() bool { return c.Env == EnvProd }

// DB says how to reach Postgres. There are two ways:
//
//   - Local dev: URL holds the whole connection string (DATABASE_URL).
//   - Prod (RDS): SecretARN names the Secrets Manager secret RDS keeps the
//     master username and password in, and Host, Port and Name say where the
//     database is. The password rotates, so it is read at connect time, not
//     here. URL is ignored.
type DB struct {
	// URL is DATABASE_URL. Used only when SecretARN is empty.
	URL string
	// SecretARN is DB_SECRET_ARN.
	SecretARN string
	// Host is DB_HOST, the RDS endpoint address.
	Host string
	// Port is DB_PORT, default 5432.
	Port int
	// Name is DB_NAME, the database name.
	Name string
}

// UsesSecret reports whether credentials come from Secrets Manager.
func (d DB) UsesSecret() bool { return d.SecretARN != "" }

// LoadDB reads only the database settings. lmctl uses it, because it needs
// the database but none of the HTTP server settings.
func LoadDB(getenv func(string) string) (DB, error) {
	d, missing, invalid := loadDB(getenv)
	return d, problems(missing, invalid)
}

func loadDB(getenv func(string) string) (d DB, missing, invalid []string) {
	get := func(key string) string { return strings.TrimSpace(getenv(key)) }

	d.SecretARN = get("DB_SECRET_ARN")
	if !d.UsesSecret() {
		d.URL = get("DATABASE_URL")
		if d.URL == "" {
			missing = append(missing, "DATABASE_URL (or DB_SECRET_ARN with DB_HOST and DB_NAME)")
		}
		return d, missing, nil
	}

	d.Host = get("DB_HOST")
	d.Name = get("DB_NAME")
	d.Port = 5432
	if d.Host == "" {
		missing = append(missing, "DB_HOST (required with DB_SECRET_ARN)")
	}
	if d.Name == "" {
		missing = append(missing, "DB_NAME (required with DB_SECRET_ARN)")
	}
	if p := get("DB_PORT"); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil || port < 1 || port > 65535 {
			invalid = append(invalid, fmt.Sprintf("DB_PORT must be a port number, got %q", p))
		} else {
			d.Port = port
		}
	}
	return d, missing, invalid
}

// problems joins every missing and invalid setting into one error, or
// returns nil when there are none.
func problems(missing, invalid []string) error {
	var out []string
	if len(missing) > 0 {
		out = append(out, "missing required env vars: "+strings.Join(missing, ", "))
	}
	out = append(out, invalid...)
	if len(out) > 0 {
		return errors.New("config: " + strings.Join(out, "; "))
	}
	return nil
}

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

	dbCfg, missing, invalid := loadDB(getenv)
	cfg := Config{
		Env:                get("APP_ENV", EnvLocal),
		HTTPAddr:           get("HTTP_ADDR", ":8080"),
		DB:                 dbCfg,
		AppOrigin:          strings.TrimSuffix(get("APP_ORIGIN", "http://localhost:5173"), "/"),
		OriginVerifySecret: get("ORIGIN_VERIFY_SECRET", ""),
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

	tz := get("APP_TIMEZONE", DefaultTimezone)
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" {
		invalid = append(invalid, fmt.Sprintf("APP_TIMEZONE must be an IANA time zone like %s, got %q", DefaultTimezone, tz))
	}
	cfg.Location = loc

	if err := problems(missing, invalid); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
