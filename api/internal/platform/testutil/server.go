package testutil

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/server"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// AppOrigin is the APP_ORIGIN of a TestServer. Send it as the Origin header
// on every non GET request.
const AppOrigin = "http://localhost:5173"

// TestServer is the full API router on a fresh test database.
type TestServer struct {
	*httptest.Server
	Pool *pgxpool.Pool
}

// NewTestServer starts the real router (every middleware and route) on a
// fresh schema from NewTestDB. Both are closed when the test ends. Its
// clock is the real one in UTC; use NewTestServerWithClock when the test
// depends on today's date.
func NewTestServer(t *testing.T) *TestServer {
	t.Helper()
	return NewTestServerWithClock(t, clock.NewSystem(time.UTC))
}

// NewTestServerWithClock is NewTestServer with clk as the server's clock,
// for example clock.Fixed to pin "today".
func NewTestServerWithClock(t *testing.T, clk clock.Clock) *TestServer {
	t.Helper()
	pool := NewTestDB(t)
	q := store.New(pool)
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Pool:       pool,
		Queries:    q,
		Config:     config.Config{AppOrigin: AppOrigin},
		Logger:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:       auth.NewService(q),
		Accounts:   accounts.NewService(q),
		Categories: categories.NewService(q),
		Clock:      clk,
	}))
	t.Cleanup(srv.Close)
	return &TestServer{Server: srv, Pool: pool}
}

// LoginAs creates a new household with one user of the given role and
// returns a session cookie for that user. Call it twice for two separate
// households (cross household tests).
//
// The session row is inserted directly instead of logging in through the
// API: a real login runs argon2id, which is slow and limited to a few at a
// time, and endpoint tests log in a lot. The auth tests cover real logins.
func LoginAs(t *testing.T, srv *TestServer, role store.HouseholdRole) *http.Cookie {
	t.Helper()
	householdID, userID := CreateHouseholdWithUser(t, srv.Pool, role)

	token, hash := auth.NewSessionToken()
	if _, err := store.New(srv.Pool).CreateSession(t.Context(), store.CreateSessionParams{
		TokenHash:   hash,
		UserID:      userID,
		HouseholdID: householdID,
		ExpiresAt:   time.Now().Add(auth.SessionTTL),
	}); err != nil {
		t.Fatalf("creating test session: %v", err)
	}
	// Only Name and Value matter on a request cookie.
	return &http.Cookie{Name: auth.CookieName, Value: token} //nolint:gosec // G124: request cookie in a test
}
