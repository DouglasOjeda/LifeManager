package server_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/server"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const appOrigin = "http://localhost:5173"

func newTestServer(t *testing.T) (*httptest.Server, func()) {
	t.Helper()
	pool := testutil.NewTestDB(t)
	q := store.New(pool)
	h := server.NewRouter(server.Deps{
		Pool:    pool,
		Queries: q,
		Config:  config.Config{AppOrigin: appOrigin},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:    auth.NewService(q),
	})
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv, pool.Close
}

// response is what a test needs from a reply. do reads and closes the body
// itself, so callers never hold an open *http.Response.
type response struct {
	StatusCode int
	Header     http.Header
}

func do(t *testing.T, method, url, origin string) (response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{StatusCode: resp.StatusCode, Header: resp.Header}, strings.TrimSpace(string(body))
}

func errorCode(t *testing.T, body string) string {
	t.Helper()
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &b); err != nil {
		t.Fatalf("body is not the error shape: %q", body)
	}
	return b.Error.Code
}

func TestHealth(t *testing.T) {
	t.Parallel()
	srv, closePool := newTestServer(t)

	resp, body := do(t, http.MethodGet, srv.URL+"/api/v1/health", "")
	if resp.StatusCode != http.StatusOK || body != `{"status":"ok"}` {
		t.Fatalf("health = %d %s", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := resp.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := resp.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	// With the database gone, health reports it instead of crashing.
	closePool()
	resp, body = do(t, http.MethodGet, srv.URL+"/api/v1/health", "")
	if resp.StatusCode != http.StatusServiceUnavailable || body != `{"status":"db_unavailable"}` {
		t.Fatalf("health with DB down = %d %s", resp.StatusCode, body)
	}
}

func TestRouterErrors(t *testing.T) {
	t.Parallel()
	srv, _ := newTestServer(t)

	tests := []struct {
		name   string
		method string
		path   string
		origin string
		status int
		code   string
	}{
		{"POST without origin is forbidden", http.MethodPost, "/api/v1/health", "", http.StatusForbidden, "forbidden"},
		{"POST with origin on GET route", http.MethodPost, "/api/v1/health", appOrigin, http.StatusMethodNotAllowed, "method_not_allowed"},
		{"unknown API path", http.MethodGet, "/api/v1/nope", "", http.StatusNotFound, "not_found"},
		{"unknown path outside API", http.MethodGet, "/nope", "", http.StatusNotFound, "not_found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, body := do(t, tt.method, srv.URL+tt.path, tt.origin)
			if resp.StatusCode != tt.status {
				t.Fatalf("status = %d, want %d (%s)", resp.StatusCode, tt.status, body)
			}
			if got := errorCode(t, body); got != tt.code {
				t.Fatalf("code = %q, want %q", got, tt.code)
			}
		})
	}
}
