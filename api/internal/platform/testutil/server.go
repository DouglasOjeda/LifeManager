package testutil

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/server"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// AppOrigin is the APP_ORIGIN of a TestServer. Send it as the Origin header
// on every non GET request.
const AppOrigin = "http://localhost:5173"

// TestPassword is the password LoginAs gives its users.
const TestPassword = "correct horse battery staple"

// TestServer is the full API router on a fresh test database.
type TestServer struct {
	*httptest.Server
	Pool *pgxpool.Pool
}

// NewTestServer starts the real router (every middleware and route) on a
// fresh schema from NewTestDB. Both are closed when the test ends.
func NewTestServer(t *testing.T) *TestServer {
	t.Helper()
	pool := NewTestDB(t)
	q := store.New(pool)
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Pool:    pool,
		Queries: q,
		Config:  config.Config{AppOrigin: AppOrigin},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:    auth.NewService(q),
	}))
	t.Cleanup(srv.Close)
	return &TestServer{Server: srv, Pool: pool}
}

var testPasswordHash = sync.OnceValues(func() (string, error) {
	return auth.HashPassword(TestPassword)
})

// LoginAs creates a new household with one user of the given role, logs in
// through POST /api/v1/auth/login and returns the session cookie. Call it
// twice for two separate households (cross household tests).
func LoginAs(t *testing.T, srv *TestServer, role store.HouseholdRole) *http.Cookie {
	t.Helper()
	_, userID := CreateHouseholdWithUser(t, srv.Pool, role)
	q := store.New(srv.Pool)

	hash, err := testPasswordHash()
	if err != nil {
		t.Fatalf("hashing test password: %v", err)
	}
	if err := q.UpdateUserPassword(t.Context(), store.UpdateUserPasswordParams{ID: userID, PasswordHash: hash}); err != nil {
		t.Fatalf("setting test password: %v", err)
	}
	user, err := q.GetUserByID(t.Context(), userID)
	if err != nil {
		t.Fatalf("loading test user: %v", err)
	}

	body, err := json.Marshal(map[string]string{"email": user.Email, "password": TestPassword})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/api/v1/auth/login", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", AppOrigin)
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("logging in: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("login as %s: status %d: %s", role, resp.StatusCode, b)
	}
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName && c.Value != "" {
			return c
		}
	}
	t.Fatalf("login as %s: no %s cookie in the response", role, auth.CookieName)
	return nil
}
