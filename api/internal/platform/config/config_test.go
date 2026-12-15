package config

import (
	"log/slog"
	"strings"
	"testing"
)

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{"DATABASE_URL": "postgres://x"}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Config{
		Env:         EnvLocal,
		HTTPAddr:    ":8080",
		DatabaseURL: "postgres://x",
		AppOrigin:   "http://localhost:5173",
		LogLevel:    slog.LevelInfo,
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
	}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Config{
		Env:                EnvProd,
		HTTPAddr:           ":9000",
		DatabaseURL:        "postgres://y",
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
