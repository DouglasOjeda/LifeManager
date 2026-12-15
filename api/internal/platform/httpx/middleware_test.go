package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var okHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

func TestOriginCheck(t *testing.T) {
	const appOrigin = "http://localhost:5173"
	tests := []struct {
		name   string
		method string
		origin string
		want   int
	}{
		{"GET without origin passes", http.MethodGet, "", http.StatusOK},
		{"HEAD without origin passes", http.MethodHead, "", http.StatusOK},
		{"OPTIONS without origin passes", http.MethodOptions, "", http.StatusOK},
		{"POST with matching origin passes", http.MethodPost, appOrigin, http.StatusOK},
		{"POST without origin is forbidden", http.MethodPost, "", http.StatusForbidden},
		{"POST from another site is forbidden", http.MethodPost, "https://evil.example", http.StatusForbidden},
		{"POST with origin prefix trick is forbidden", http.MethodPost, appOrigin + ".evil.example", http.StatusForbidden},
		{"PUT without origin is forbidden", http.MethodPut, "", http.StatusForbidden},
		{"PATCH without origin is forbidden", http.MethodPatch, "", http.StatusForbidden},
		{"DELETE without origin is forbidden", http.MethodDelete, "", http.StatusForbidden},
		{"DELETE with matching origin passes", http.MethodDelete, appOrigin, http.StatusOK},
	}
	h := OriginCheck(appOrigin)(okHandler)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, "/api/v1/health", nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusForbidden && decodeErrorBody(t, rec).Error.Code != "forbidden" {
				t.Fatalf("body = %s, want forbidden error", rec.Body.String())
			}
		})
	}
}

func TestOriginVerify(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		header string
		want   int
	}{
		{"empty secret is a no op", "", "", http.StatusOK},
		{"empty secret ignores any header", "", "whatever", http.StatusOK},
		{"matching header passes", "s3cret", "s3cret", http.StatusOK},
		{"missing header is forbidden", "s3cret", "", http.StatusForbidden},
		{"wrong header is forbidden", "s3cret", "s3cre", http.StatusForbidden},
		{"longer header is forbidden", "s3cret", "s3cret!", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := OriginVerify(tt.secret)(okHandler)
			r := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
			if tt.header != "" {
				r.Header.Set(OriginVerifyHeader, tt.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			if tt.want == http.StatusForbidden && decodeErrorBody(t, rec).Error.Code != "forbidden" {
				t.Fatalf("body = %s, want forbidden error", rec.Body.String())
			}
		})
	}
}

func TestNoStore(t *testing.T) {
	rec := httptest.NewRecorder()
	NoStore(okHandler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
}

func TestRecoverer(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := Recoverer(logger)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if b := decodeErrorBody(t, rec); b.Error.Code != "internal" || strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("body = %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "boom") {
		t.Fatalf("panic not logged: %s", logs.String())
	}
}

func TestRequestLoggerSkipsSecrets(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := RequestLogger(logger)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	r := httptest.NewRequest(http.MethodPost, "/api/v1/things?x=1", strings.NewReader(`{"password":"hunter2"}`))
	r.Header.Set("Cookie", "lm_session=topsecret")
	h.ServeHTTP(httptest.NewRecorder(), r)

	line := logs.String()
	for _, want := range []string{"method=POST", "path=/api/v1/things", "status=418", "duration_ms="} {
		if !strings.Contains(line, want) {
			t.Errorf("log line missing %q: %s", want, line)
		}
	}
	for _, secret := range []string{"hunter2", "topsecret"} {
		if strings.Contains(line, secret) {
			t.Errorf("log line leaks %q: %s", secret, line)
		}
	}
}
