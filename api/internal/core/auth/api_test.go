package auth_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/config"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/server"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const password = "a perfectly fine password"

// response is what a test needs from a reply; the body is already read.
type response struct {
	Status int
	Header http.Header
	Body   string
	cookie *http.Cookie
}

// sessionCookie returns the lm_session cookie the response set, or nil.
func (r response) sessionCookie() *http.Cookie { return r.cookie }

type reqOpts struct {
	body   string
	cookie *http.Cookie
	origin string // defaults to testutil.AppOrigin; "-" sends none
	ua     string
}

func send(t *testing.T, baseURL, method, path string, o reqOpts) response {
	t.Helper()
	var body io.Reader
	if o.body != "" {
		body = strings.NewReader(o.body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, baseURL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	switch o.origin {
	case "":
		req.Header.Set("Origin", testutil.AppOrigin)
	case "-":
	default:
		req.Header.Set("Origin", o.origin)
	}
	if o.body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if o.cookie != nil {
		req.AddCookie(o.cookie)
	}
	if o.ua != "" {
		req.Header.Set("User-Agent", o.ua)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	r := response{Status: resp.StatusCode, Header: resp.Header, Body: strings.TrimSpace(string(b))}
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName {
			r.cookie = c
		}
	}
	return r
}

func loginBody(email, pw string) string {
	b, _ := json.Marshal(map[string]string{"email": email, "password": pw})
	return string(b)
}

func login(t *testing.T, srv *testutil.TestServer, email, pw string) response {
	t.Helper()
	return send(t, srv.URL, http.MethodPost, "/api/v1/auth/login", reqOpts{body: loginBody(email, pw)})
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func wantError(t *testing.T, r response, status int, code string) errorBody {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d (%s)", r.Status, status, r.Body)
	}
	var b errorBody
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatalf("body is not the error shape: %q", r.Body)
	}
	if b.Error.Code != code {
		t.Fatalf("code = %q, want %q (%s)", b.Error.Code, code, r.Body)
	}
	return b
}

type meBody struct {
	User struct {
		ID          uuid.UUID `json:"id"`
		Email       string    `json:"email"`
		DisplayName string    `json:"display_name"`
	} `json:"user"`
	Household struct {
		ID   uuid.UUID `json:"id"`
		Name string    `json:"name"`
		Role string    `json:"role"`
	} `json:"household"`
}

type testUser struct {
	ID          uuid.UUID
	HouseholdID uuid.UUID
	Email       string
}

// createUser makes a household and a user with the given role whose
// password is the package's password constant.
func createUser(t *testing.T, pool *pgxpool.Pool, role store.HouseholdRole) testUser {
	t.Helper()
	householdID, userID := testutil.CreateHouseholdWithUser(t, pool, role)
	q := store.New(pool)
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.UpdateUserPassword(t.Context(), store.UpdateUserPasswordParams{ID: userID, PasswordHash: hash}); err != nil {
		t.Fatal(err)
	}
	u, err := q.GetUserByID(t.Context(), userID)
	if err != nil {
		t.Fatal(err)
	}
	return testUser{ID: userID, HouseholdID: householdID, Email: u.Email}
}

func TestLoginSuccess(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)

	// Email matching ignores case and surrounding spaces.
	r := login(t, srv, "  "+strings.ToUpper(u.Email)+" ", password)
	if r.Status != http.StatusOK {
		t.Fatalf("status = %d (%s)", r.Status, r.Body)
	}

	c := r.sessionCookie()
	switch {
	case c == nil || c.Value == "":
		t.Fatal("no session cookie")
	case !c.HttpOnly:
		t.Error("cookie is not HttpOnly")
	case c.Secure:
		t.Error("cookie is Secure on an http origin")
	case c.SameSite != http.SameSiteLaxMode:
		t.Errorf("SameSite = %v, want Lax", c.SameSite)
	case c.Path != "/":
		t.Errorf("Path = %q, want /", c.Path)
	case c.MaxAge != 30*24*60*60:
		t.Errorf("MaxAge = %d, want 30 days", c.MaxAge)
	}

	var b meBody
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatal(err)
	}
	if b.User.ID != u.ID || b.User.Email != u.Email || b.User.DisplayName == "" {
		t.Errorf("user = %+v, want %s %s", b.User, u.ID, u.Email)
	}
	if b.Household.ID != u.HouseholdID || b.Household.Name == "" || b.Household.Role != "owner" {
		t.Errorf("household = %+v, want %s as owner", b.Household, u.HouseholdID)
	}
	for _, secret := range []string{"password", "argon2", c.Value} {
		if strings.Contains(r.Body, secret) {
			t.Errorf("login body contains %q: %s", secret, r.Body)
		}
	}

	// The session stores only the token's hash.
	var stored []byte
	if err := srv.Pool.QueryRow(t.Context(), "SELECT token_hash FROM sessions WHERE user_id = $1", u.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, auth.HashToken(c.Value)) {
		t.Error("stored token_hash is not sha256 of the cookie token")
	}

	// /me returns the same shape.
	me := send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: c})
	if me.Status != http.StatusOK || me.Body != r.Body {
		t.Errorf("/me = %d %s, want 200 with the login body %s", me.Status, me.Body, r.Body)
	}
}

func TestLoginSecureCookieOnHTTPS(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	q := store.New(pool)
	const origin = "https://app.example.com"
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Pool:    pool,
		Queries: q,
		Config:  config.Config{AppOrigin: origin},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:    auth.NewService(q),
	}))
	t.Cleanup(srv.Close)
	u := createUser(t, pool, store.HouseholdRoleOwner)

	r := send(t, srv.URL, http.MethodPost, "/api/v1/auth/login", reqOpts{body: loginBody(u.Email, password), origin: origin})
	if r.Status != http.StatusOK {
		t.Fatalf("status = %d (%s)", r.Status, r.Body)
	}
	if c := r.sessionCookie(); c == nil || !c.Secure {
		t.Errorf("cookie = %+v, want Secure on an https origin", c)
	}
}

func TestLoginFailuresLookTheSame(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	good := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	disabled := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	if err := store.New(srv.Pool).DisableUser(t.Context(), disabled.ID); err != nil {
		t.Fatal(err)
	}
	// testutil's default users have a hash no password matches.
	_, unusableID := testutil.CreateHouseholdWithUser(t, srv.Pool, store.HouseholdRoleOwner)
	unusable, err := store.New(srv.Pool).GetUserByID(t.Context(), unusableID)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, email, pw string
	}{
		{"wrong password", good.Email, password + "x"},
		{"unknown email", "nobody@example.com", password},
		{"disabled user", disabled.Email, password},
		{"unusable stored hash", unusable.Email, testutil.UnusableHash},
		{"oversized password", good.Email, strings.Repeat("a", 10_000)},
	}
	var first string
	for _, tt := range tests {
		r := login(t, srv, tt.email, tt.pw)
		b := wantError(t, r, http.StatusUnauthorized, "unauthenticated")
		if b.Error.Message != "invalid email or password" {
			t.Errorf("%s: message = %q", tt.name, b.Error.Message)
		}
		if r.sessionCookie() != nil {
			t.Errorf("%s: set a cookie", tt.name)
		}
		if first == "" {
			first = r.Body
		} else if r.Body != first {
			t.Errorf("%s: body %s differs from %s", tt.name, r.Body, first)
		}
	}
}

func TestLoginValidation(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	for _, body := range []string{`{}`, `{"email":"a@b.c"}`, `{"password":"x"}`, `{"email":" ","password":"x"}`, `not json`} {
		r := send(t, srv.URL, http.MethodPost, "/api/v1/auth/login", reqOpts{body: body})
		wantError(t, r, http.StatusBadRequest, "validation_failed")
	}
}

func TestLoginWithoutHousehold(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.New(srv.Pool).CreateUser(t.Context(), store.CreateUserParams{
		Email: "lonely@example.com", DisplayName: "Lonely", PasswordHash: hash,
	}); err != nil {
		t.Fatal(err)
	}
	r := login(t, srv, "lonely@example.com", password)
	wantError(t, r, http.StatusForbidden, "forbidden")
	if r.sessionCookie() != nil {
		t.Error("set a cookie")
	}
}

func TestLoginRequiresOrigin(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	for _, origin := range []string{"-", "https://evil.example"} {
		r := send(t, srv.URL, http.MethodPost, "/api/v1/auth/login", reqOpts{body: loginBody(u.Email, password), origin: origin})
		wantError(t, r, http.StatusForbidden, "forbidden")
		if r.sessionCookie() != nil {
			t.Errorf("origin %q: set a cookie", origin)
		}
	}
}

func TestLoginRateLimitByEmail(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)

	for i := 1; i <= 10; i++ {
		wantError(t, login(t, srv, u.Email, "wrong password!"), http.StatusUnauthorized, "unauthenticated")
	}
	wantError(t, login(t, srv, u.Email, "wrong password!"), http.StatusTooManyRequests, "rate_limited")
	// Even the right password is refused until the window ends, and the
	// email limit ignores case.
	r := login(t, srv, strings.ToUpper(u.Email), password)
	wantError(t, r, http.StatusTooManyRequests, "rate_limited")
	if r.sessionCookie() != nil {
		t.Error("rate limited login set a cookie")
	}
}

func TestLoginRateLimitParallelBurst(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)

	// All 30 at once: the limit must hold even when no attempt has
	// finished its password check yet.
	const n = 30
	statuses := make(chan int, n)
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() { statuses <- login(t, srv, u.Email, "wrong password!").Status })
	}
	wg.Wait()
	close(statuses)

	counts := map[int]int{}
	for s := range statuses {
		counts[s]++
	}
	if counts[http.StatusUnauthorized] != 10 || counts[http.StatusTooManyRequests] != n-10 {
		t.Errorf("statuses = %v, want 10 x 401 and %d x 429", counts, n-10)
	}
}

func TestLoginRateLimitByIP(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)

	// Ten different unknown emails from one IP (every test request comes
	// from 127.0.0.1).
	for i := range 10 {
		email := "nobody" + string(rune('a'+i)) + "@example.com"
		wantError(t, login(t, srv, email, password), http.StatusUnauthorized, "unauthenticated")
	}
	wantError(t, login(t, srv, u.Email, password), http.StatusTooManyRequests, "rate_limited")
}

func TestLoginSuccessResetsEmailLimit(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := auth.NewService(store.New(pool))
	u := createUser(t, pool, store.HouseholdRoleOwner)
	ctx := t.Context()

	// A new IP per attempt so only the email limit is in play.
	ip := func(i int) string { return "10.0.0." + string(rune('0'+i%10)) + "0" }
	for i := range 9 {
		if _, _, err := svc.Login(ctx, u.Email, "wrong", "", ip(i)); err != auth.ErrInvalidCredentials { //nolint:errorlint // sentinel, unwrapped
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if _, _, err := svc.Login(ctx, u.Email, password, "", "10.1.0.1"); err != nil {
		t.Fatalf("right password after 9 failures: %v", err)
	}
	// Without the reset, the second failure here would reach 11.
	for i := range 10 {
		if _, _, err := svc.Login(ctx, u.Email, "wrong", "", "10.2.0."+string(rune('0'+i))); err != auth.ErrInvalidCredentials { //nolint:errorlint // sentinel, unwrapped
			t.Fatalf("attempt %d after reset: %v", i+1, err)
		}
	}
	if _, _, err := svc.Login(ctx, u.Email, "wrong", "", "10.3.0.1"); err != auth.ErrRateLimited { //nolint:errorlint // sentinel, unwrapped
		t.Fatalf("11th failure after reset: %v, want ErrRateLimited", err)
	}
}

func TestLoginStoresUserAgentAndIP(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)

	// Invalid UTF-8 would make Postgres reject the insert.
	ua := "Mozilla/5.0 \xff " + strings.Repeat("x", 1000)
	r := send(t, srv.URL, http.MethodPost, "/api/v1/auth/login", reqOpts{body: loginBody(u.Email, password), ua: ua})
	if r.Status != http.StatusOK {
		t.Fatalf("status = %d (%s)", r.Status, r.Body)
	}
	// net/http refuses a NUL in a header, so that case goes straight to
	// the service.
	svc := auth.NewService(store.New(srv.Pool))
	if _, _, err := svc.Login(t.Context(), u.Email, password, "Nul\x00Agent", "not an ip"); err != nil {
		t.Fatalf("Login with a NUL user agent: %v", err)
	}

	rows, err := srv.Pool.Query(t.Context(),
		"SELECT user_agent, coalesce(host(ip), '') FROM sessions WHERE user_id = $1 ORDER BY created_at", u.ID)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ ua, ip string }
	var got []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.ua, &r.ip); err != nil {
			t.Fatal(err)
		}
		got = append(got, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d sessions, want 2", len(got))
	}
	if !strings.HasPrefix(got[0].ua, "Mozilla/5.0  x") || len(got[0].ua) > 512 {
		t.Errorf("user_agent = %q... (len %d)", got[0].ua[:min(len(got[0].ua), 40)], len(got[0].ua))
	}
	if got[0].ip != "127.0.0.1" {
		t.Errorf("ip = %q, want 127.0.0.1", got[0].ip)
	}
	if got[1].ua != "NulAgent" || got[1].ip != "" {
		t.Errorf("second session = %+v, want NulAgent with no ip", got[1])
	}
}

func TestMe(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	cookie := testutil.LoginAs(t, srv, store.HouseholdRoleEditor)

	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{}), http.StatusUnauthorized, "unauthenticated")

	r := send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: cookie})
	if r.Status != http.StatusOK {
		t.Fatalf("with cookie: %d %s", r.Status, r.Body)
	}
	var b meBody
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatal(err)
	}
	if b.Household.Role != "editor" {
		t.Errorf("role = %q, want editor", b.Household.Role)
	}

	tampered := *cookie //nolint:gosec // G124: request cookie in a test
	last := tampered.Value[len(tampered.Value)-1]
	if last == 'A' {
		last = 'B'
	} else {
		last = 'A'
	}
	tampered.Value = tampered.Value[:len(tampered.Value)-1] + string(last)
	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: &tampered}), http.StatusUnauthorized, "unauthenticated")

	garbage := &http.Cookie{Name: auth.CookieName, Value: "not-a-token"} //nolint:gosec // G124: request cookie in a test
	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: garbage}), http.StatusUnauthorized, "unauthenticated")
}

// insertSession writes a session row directly, for states login cannot
// produce (already expired, nearly expired).
func insertSession(t *testing.T, pool *pgxpool.Pool, u testUser, expiresAt time.Time) (*http.Cookie, store.Session) {
	t.Helper()
	token, hash := auth.NewSessionToken()
	s, err := store.New(pool).CreateSession(t.Context(), store.CreateSessionParams{
		TokenHash: hash, UserID: u.ID, HouseholdID: u.HouseholdID, ExpiresAt: expiresAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &http.Cookie{Name: auth.CookieName, Value: token}, s //nolint:gosec // G124: request cookie in a test
}

func sessionTimes(t *testing.T, pool *pgxpool.Pool, id uuid.UUID) (expires, lastSeen time.Time) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), "SELECT expires_at, last_seen_at FROM sessions WHERE id = $1", id).Scan(&expires, &lastSeen); err != nil {
		t.Fatal(err)
	}
	return expires, lastSeen
}

func TestMeExpiredSession(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	// Expiry is checked against the database clock, so the row has to be
	// in the past already.
	cookie, _ := insertSession(t, srv.Pool, u, time.Now().Add(-time.Minute))
	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: cookie}), http.StatusUnauthorized, "unauthenticated")
}

func TestMeAfterLosingAccess(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	ctx := t.Context()

	disabled := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	c1, _ := insertSession(t, srv.Pool, disabled, time.Now().Add(time.Hour))
	if err := store.New(srv.Pool).DisableUser(ctx, disabled.ID); err != nil {
		t.Fatal(err)
	}
	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: c1}), http.StatusUnauthorized, "unauthenticated")

	removed := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	c2, _ := insertSession(t, srv.Pool, removed, time.Now().Add(time.Hour))
	if _, err := srv.Pool.Exec(ctx, "DELETE FROM household_members WHERE user_id = $1", removed.ID); err != nil {
		t.Fatal(err)
	}
	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: c2}), http.StatusUnauthorized, "unauthenticated")
}

func TestLogout(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	cookie := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)

	wantError(t, send(t, srv.URL, http.MethodPost, "/api/v1/auth/logout", reqOpts{}), http.StatusUnauthorized, "unauthenticated")
	wantError(t, send(t, srv.URL, http.MethodPost, "/api/v1/auth/logout", reqOpts{cookie: cookie, origin: "-"}), http.StatusForbidden, "forbidden")

	r := send(t, srv.URL, http.MethodPost, "/api/v1/auth/logout", reqOpts{cookie: cookie})
	if r.Status != http.StatusNoContent {
		t.Fatalf("logout = %d %s", r.Status, r.Body)
	}
	c := r.sessionCookie()
	if c == nil || c.Value != "" || c.MaxAge >= 0 || !c.HttpOnly || c.Path != "/" {
		t.Errorf("logout cookie = %+v, want an empty HttpOnly cookie on / that expires now", c)
	}

	wantError(t, send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: cookie}), http.StatusUnauthorized, "unauthenticated")
	var n int
	if err := srv.Pool.QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d sessions left after logout, want 0", n)
	}
}

func TestSlidingExpiry(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	u := createUser(t, srv.Pool, store.HouseholdRoleOwner)
	day := 24 * time.Hour

	// 10 days left: extended to 30.
	c10, s10 := insertSession(t, srv.Pool, u, time.Now().Add(10*day))
	if r := send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: c10}); r.Status != http.StatusOK {
		t.Fatalf("/me = %d %s", r.Status, r.Body)
	}
	expires, _ := sessionTimes(t, srv.Pool, s10.ID)
	if left := time.Until(expires); left < 29*day || left > 30*day {
		t.Errorf("10 day session now has %v left, want about 30 days", left)
	}

	// 20 days left and seen just now: no write at all.
	c20, s20 := insertSession(t, srv.Pool, u, time.Now().Add(20*day))
	if r := send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: c20}); r.Status != http.StatusOK {
		t.Fatalf("/me = %d %s", r.Status, r.Body)
	}
	expires, lastSeen := sessionTimes(t, srv.Pool, s20.ID)
	if !expires.Equal(s20.ExpiresAt) {
		t.Errorf("20 day session expiry moved from %v to %v", s20.ExpiresAt, expires)
	}
	if !lastSeen.Equal(s20.LastSeenAt) {
		t.Errorf("last_seen_at written within a minute of the last one")
	}

	// 20 days left, last seen 2 minutes ago: last_seen_at moves, expiry
	// does not.
	old := time.Now().Add(-2 * time.Minute)
	if err := store.New(srv.Pool).TouchSession(t.Context(), store.TouchSessionParams{ID: s20.ID, LastSeenAt: old, ExpiresAt: s20.ExpiresAt}); err != nil {
		t.Fatal(err)
	}
	if r := send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: c20}); r.Status != http.StatusOK {
		t.Fatalf("/me = %d %s", r.Status, r.Body)
	}
	expires, lastSeen = sessionTimes(t, srv.Pool, s20.ID)
	if !expires.Equal(s20.ExpiresAt) {
		t.Errorf("20 day session expiry moved from %v to %v", s20.ExpiresAt, expires)
	}
	if time.Since(lastSeen) > time.Minute {
		t.Errorf("last_seen_at = %v, want about now", lastSeen)
	}
}

func TestRequireRole(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	svc := auth.NewService(store.New(srv.Pool))

	r := chi.NewRouter()
	r.Use(auth.LoadSession(svc))
	r.With(auth.CanWrite).Post("/write", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, string(auth.MustPrincipal(r.Context()).Role))
	})
	r.With(auth.RequireRole(auth.Owner)).Post("/owner", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	routes := httptest.NewServer(r)
	t.Cleanup(routes.Close)

	tests := []struct {
		role      store.HouseholdRole
		write     int
		ownerOnly int
	}{
		{store.HouseholdRoleOwner, http.StatusOK, http.StatusNoContent},
		{store.HouseholdRoleEditor, http.StatusOK, http.StatusForbidden},
		{store.HouseholdRoleViewer, http.StatusForbidden, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(string(tt.role), func(t *testing.T) {
			t.Parallel()
			cookie := testutil.LoginAs(t, srv, tt.role)
			got := send(t, routes.URL, http.MethodPost, "/write", reqOpts{cookie: cookie})
			if got.Status != tt.write {
				t.Errorf("/write = %d %s, want %d", got.Status, got.Body, tt.write)
			}
			if got.Status == http.StatusForbidden {
				wantError(t, got, http.StatusForbidden, "forbidden")
			}
			if got.Status == http.StatusOK && got.Body != string(tt.role) {
				t.Errorf("principal role = %q, want %q", got.Body, tt.role)
			}
			if got := send(t, routes.URL, http.MethodPost, "/owner", reqOpts{cookie: cookie}); got.Status != tt.ownerOnly {
				t.Errorf("/owner = %d, want %d", got.Status, tt.ownerOnly)
			}
		})
	}

	t.Run("no session", func(t *testing.T) {
		t.Parallel()
		wantError(t, send(t, routes.URL, http.MethodPost, "/write", reqOpts{}), http.StatusUnauthorized, "unauthenticated")
	})

	t.Run("role change applies at once", func(t *testing.T) {
		t.Parallel()
		cookie := testutil.LoginAs(t, srv, store.HouseholdRoleEditor)
		if got := send(t, routes.URL, http.MethodPost, "/write", reqOpts{cookie: cookie}); got.Status != http.StatusOK {
			t.Fatalf("editor /write = %d", got.Status)
		}
		me := send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: cookie})
		var b meBody
		if err := json.Unmarshal([]byte(me.Body), &b); err != nil {
			t.Fatal(err)
		}
		if _, err := srv.Pool.Exec(t.Context(), "UPDATE household_members SET role = 'viewer' WHERE user_id = $1", b.User.ID); err != nil {
			t.Fatal(err)
		}
		if got := send(t, routes.URL, http.MethodPost, "/write", reqOpts{cookie: cookie}); got.Status != http.StatusForbidden {
			t.Errorf("demoted /write = %d, want 403", got.Status)
		}
	})
}

func TestMustPrincipalPanicsWithoutSession(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Error("MustPrincipal did not panic")
		}
	}()
	auth.MustPrincipal(t.Context())
}

func TestDeleteExpiredSessions(t *testing.T) {
	t.Parallel()
	pool := testutil.NewTestDB(t)
	svc := auth.NewService(store.New(pool))
	u := createUser(t, pool, store.HouseholdRoleOwner)
	insertSession(t, pool, u, time.Now().Add(-time.Hour))
	live, _ := insertSession(t, pool, u, time.Now().Add(time.Hour))

	n, err := svc.DeleteExpiredSessions(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("DeleteExpiredSessions = %d, %v; want 1", n, err)
	}
	if _, err := svc.Authenticate(t.Context(), live.Value); err != nil {
		t.Errorf("live session gone: %v", err)
	}
}

// TestNoSecretsInLogs runs the whole flow with every log line captured, at
// debug level, and checks no password, hash or token shows up. Not parallel:
// it swaps the default slog logger.
func TestNoSecretsInLogs(t *testing.T) { //nolint:paralleltest // swaps slog.Default
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	prev := slog.Default()
	slog.SetDefault(logger)
	t.Cleanup(func() { slog.SetDefault(prev) })

	pool := testutil.NewTestDB(t)
	q := store.New(pool)
	srv := httptest.NewServer(server.NewRouter(server.Deps{
		Pool: pool, Queries: q, Config: config.Config{AppOrigin: testutil.AppOrigin}, Logger: logger, Auth: auth.NewService(q),
	}))
	t.Cleanup(srv.Close)
	ts := &testutil.TestServer{Server: srv, Pool: pool}
	u := createUser(t, pool, store.HouseholdRoleOwner)

	login(t, ts, u.Email, "the wrong password")
	login(t, ts, "nobody@example.com", "the wrong password")
	r := login(t, ts, u.Email, password)
	token := r.sessionCookie().Value
	send(t, srv.URL, http.MethodGet, "/api/v1/auth/me", reqOpts{cookie: r.sessionCookie()})
	send(t, srv.URL, http.MethodPost, "/api/v1/auth/logout", reqOpts{cookie: r.sessionCookie()})

	user, err := q.GetUserByID(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "login") {
		t.Fatalf("nothing was logged, the test is not checking anything: %s", logs.String())
	}
	for _, secret := range []string{password, "the wrong password", user.PasswordHash, "argon2id", token} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("logs contain %q:\n%s", secret, logs.String())
		}
	}
}
