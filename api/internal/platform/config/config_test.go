package config

import (
	"log/slog"
	"strings"
	"testing"
)

// fakeARN is shaped like an RDS secret ARN. It names no real secret.
const fakeARN = "arn:aws:secretsmanager:us-east-1:111111111111:secret:rds!db-example"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Location.String(); got != "America/Chicago" {
		t.Errorf("Location = %s, want America/Chicago", got)
	}
	cfg.Location = nil // compared above; *time.Location is a pointer
	want := Config{
		Env:       EnvLocal,
		HTTPAddr:  ":8080",
		DB:        DB{URL: "postgres://x"},
		AppOrigin: "http://localhost:5173",
		LogLevel:  slog.LevelInfo,
	}
	if cfg != want {
		t.Fatalf("Load = %+v, want %+v", cfg, want)
	}
	if cfg.IsProd() {
		t.Fatal("IsProd = true for local")
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"APP_ENV":              "prod",
		"HTTP_ADDR":            ":9000",
		"DATABASE_URL":         "postgres://y",
		"APP_ORIGIN":           "https://app.example.com/",
		"ORIGIN_VERIFY_SECRET": "s3cret",
		"LOG_LEVEL":            "debug",
		"APP_TIMEZONE":         "America/New_York",
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := cfg.Location.String(); got != "America/New_York" {
		t.Errorf("Location = %s, want America/New_York", got)
	}
	cfg.Location = nil
	want := Config{
		Env:                EnvProd,
		HTTPAddr:           ":9000",
		DB:                 DB{URL: "postgres://y"},
		AppOrigin:          "https://app.example.com",
		OriginVerifySecret: "s3cret",
		LogLevel:           slog.LevelDebug,
	}
	if cfg != want {
		t.Fatalf("Load = %+v, want %+v", cfg, want)
	}
	if !cfg.IsProd() {
		t.Fatal("IsProd = false for prod")
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "missing database url",
			env:  map[string]string{},
			want: []string{"missing required env vars: DATABASE_URL"},
		},
		{
			name: "blank database url counts as missing",
			env:  map[string]string{"DATABASE_URL": "   "},
			want: []string{"DATABASE_URL"},
		},
		{
			name: "prod needs origin and origin verify secret",
			env:  map[string]string{"APP_ENV": "prod", "DATABASE_URL": "postgres://x"},
			want: []string{"APP_ORIGIN (required when APP_ENV=prod)", "ORIGIN_VERIFY_SECRET (required when APP_ENV=prod)"},
		},
		{
			name: "prod with origin but no secret",
			env:  map[string]string{"APP_ENV": "prod", "DATABASE_URL": "postgres://x", "APP_ORIGIN": "https://app.example.com"},
			want: []string{"missing required env vars: ORIGIN_VERIFY_SECRET"},
		},
		{
			name: "secret needs host and name",
			env:  map[string]string{"DB_SECRET_ARN": fakeARN},
			want: []string{"DB_HOST (required with DB_SECRET_ARN)", "DB_NAME (required with DB_SECRET_ARN)"},
		},
		{
			name: "bad port",
			env:  map[string]string{"DB_SECRET_ARN": "arn", "DB_HOST": "h", "DB_NAME": "n", "DB_PORT": "99999"},
			want: []string{`DB_PORT must be a port number, got "99999"`},
		},
		{
			name: "unknown time zone",
			env:  map[string]string{"DATABASE_URL": "postgres://x", "APP_TIMEZONE": "Mars/Olympus"},
			want: []string{`APP_TIMEZONE must be an IANA time zone like America/Chicago, got "Mars/Olympus"`},
		},
		{
			name: "every problem at once",
			env:  map[string]string{"APP_ENV": "staging", "LOG_LEVEL": "loud"},
			want: []string{"DATABASE_URL", `APP_ENV must be "local" or "prod", got "staging"`, `LOG_LEVEL must be debug, info, warn or error, got "loud"`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(env(tt.env))
			if err == nil {
				t.Fatal("Load returned no error")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not mention %q", err, w)
				}
			}
		})
	}
}

func TestLoadDB(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want DB
	}{
		{
			name: "local url",
			env:  map[string]string{"DATABASE_URL": "postgres://x"},
			want: DB{URL: "postgres://x"},
		},
		{
			name: "secret with default port, url ignored",
			env: map[string]string{
				"DATABASE_URL":  "postgres://ignored",
				"DB_SECRET_ARN": fakeARN,
				"DB_HOST":       "db.example.internal",
				"DB_NAME":       "lifemanager",
			},
			want: DB{SecretARN: fakeARN, Host: "db.example.internal", Port: 5432, Name: "lifemanager"},
		},
		{
			name: "secret with port",
			env:  map[string]string{"DB_SECRET_ARN": "arn", "DB_HOST": "h", "DB_NAME": "n", "DB_PORT": "6543"},
			want: DB{SecretARN: "arn", Host: "h", Port: 6543, Name: "n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadDB(env(tt.env))
			if err != nil {
				t.Fatalf("LoadDB: %v", err)
			}
			if got != tt.want {
				t.Fatalf("LoadDB = %+v, want %+v", got, tt.want)
			}
			if got.UsesSecret() != (tt.want.SecretARN != "") {
				t.Fatalf("UsesSecret = %v", got.UsesSecret())
			}
		})
	}
}

func TestLoadSecretNeedsNoDatabaseURL(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DB_SECRET_ARN": "arn", "DB_HOST": "h", "DB_NAME": "n"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.DB.UsesSecret() || cfg.DB.URL != "" {
		t.Fatalf("DB = %+v", cfg.DB)
	}
}
