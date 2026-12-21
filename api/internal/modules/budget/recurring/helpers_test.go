package recurring_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/recurring"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

var chicago = func() *time.Location {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		panic(err)
	}
	return loc
}()

// settableClock is a clock tests can move, so one server can see time pass.
// It starts on Tuesday, December 15, 2026, mid morning in Chicago.
type settableClock struct {
	mu  sync.Mutex
	now time.Time
}

func newClock() *settableClock {
	return &settableClock{now: time.Date(2026, 12, 15, 10, 0, 0, 0, chicago)}
}

func (c *settableClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// setDate moves the clock to mid morning on date (YYYY-MM-DD) in Chicago.
func (c *settableClock) setDate(t *testing.T, date string) {
	t.Helper()
	d, err := time.ParseInLocation(time.DateOnly, date, chicago)
	if err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = d.Add(10 * time.Hour)
}

type env struct {
	srv   *testutil.TestServer
	clock *settableClock
	// svc is a second service on the same database and clock, for calling
	// GenerateDue directly as the job does.
	svc *recurring.Service
}

func newEnv(t *testing.T) env {
	t.Helper()
	clk := newClock()
	srv := testutil.NewTestServerWithClock(t, clk)
	return env{srv: srv, clock: clk, svc: recurring.NewService(srv.Pool, clk)}
}

type response struct {
	Status int
	Body   string
}

// send makes one request to the test server. Non GET requests carry the app
// Origin, as the browser would.
func send(t *testing.T, srv *testutil.TestServer, cookie *http.Cookie, method, path, body string) response {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+"/api/v1"+path, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", testutil.AppOrigin)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response{Status: resp.StatusCode, Body: string(b)}
}

type errorBody struct {
	Error struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	} `json:"error"`
}

func wantError(t *testing.T, r response, status int, code string) errorBody {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d: %s", r.Status, status, r.Body)
	}
	var b errorBody
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatalf("decoding error body %q: %v", r.Body, err)
	}
	if b.Error.Code != code {
		t.Fatalf("code = %q, want %q: %s", b.Error.Code, code, r.Body)
	}
	return b
}

// wantFields checks r is a 400 naming exactly the given fields.
func wantFields(t *testing.T, r response, fields ...string) {
	t.Helper()
	b := wantError(t, r, http.StatusBadRequest, "validation_failed")
	got := slices.Sorted(maps.Keys(b.Error.Fields))
	slices.Sort(fields)
	if !slices.Equal(got, fields) {
		t.Fatalf("fields = %v, want %v: %s", b.Error.Fields, fields, r.Body)
	}
}

func decode[T any](t *testing.T, r response, status int) T {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d: %s", r.Status, status, r.Body)
	}
	var v T
	if err := json.Unmarshal([]byte(r.Body), &v); err != nil {
		t.Fatalf("decoding %q: %v", r.Body, err)
	}
	return v
}

// fixture is a logged in household with the default categories and
// accounts.
type fixture struct {
	srv       *testutil.TestServer
	cookie    *http.Cookie
	household uuid.UUID
	user      uuid.UUID
	cash      uuid.UUID
	amex      uuid.UUID
}

func newFixture(t *testing.T, srv *testutil.TestServer, role store.HouseholdRole) fixture {
	t.Helper()
	f := fixture{srv: srv, cookie: testutil.LoginAs(t, srv, role)}
	me := decode[struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
		Household struct {
			ID uuid.UUID `json:"id"`
		} `json:"household"`
	}](t, f.send(t, http.MethodGet, "/auth/me", ""), http.StatusOK)
	f.household, f.user = me.Household.ID, me.User.ID
	err := pgx.BeginFunc(t.Context(), srv.Pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := categories.SeedDefaults(t.Context(), q, f.household); err != nil {
			return err
		}
		return accounts.SeedDefaults(t.Context(), q, f.household)
	})
	if err != nil {
		t.Fatalf("seeding: %v", err)
	}
	f.cash = f.queryID(t, "SELECT id FROM financial_accounts WHERE household_id = $1 AND name = 'Cash'", f.household)
	f.amex = f.queryID(t, "INSERT INTO financial_accounts (household_id, name, type) VALUES ($1, 'Amex', 'credit_card') RETURNING id", f.household)
	return f
}

func (f fixture) send(t *testing.T, method, path, body string) response {
	t.Helper()
	return send(t, f.srv, f.cookie, method, path, body)
}

func (f fixture) queryID(t *testing.T, sql string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := f.srv.Pool.QueryRow(t.Context(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("%s %v: %v", sql, args, err)
	}
	return id
}

func (f fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.srv.Pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s %v: %v", sql, args, err)
	}
	return n
}

// cat returns the id of the subcategory name under the parent with slug.
func (f fixture) cat(t *testing.T, slug, name string) uuid.UUID {
	t.Helper()
	return f.queryID(t, `SELECT c.id FROM categories c
		JOIN categories p ON p.id = c.parent_id
		WHERE c.household_id = $1 AND p.slug = $2 AND c.name = $3`, f.household, slug, name)
}

func (f fixture) parent(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	return f.queryID(t, `SELECT id FROM categories WHERE household_id = $1 AND slug = $2`, f.household, slug)
}

// ruleBody is a POST body for a monthly rule; extra is more JSON fields
// (with a leading comma) or "".
func ruleBody(name string, amount int64, cat, account uuid.UUID, day int, mode, start, extra string) string {
	return fmt.Sprintf(`{"name":%q,"amount_cents":%d,"category_id":%q,"account_id":%q,"cadence":"monthly","day_of_month":%d,"mode":%q,"starts_on":%q%s}`,
		name, amount, cat, account, day, mode, start, extra)
}

func (f fixture) createRule(t *testing.T, body string) recurring.Rule {
	t.Helper()
	return decode[recurring.Rule](t, f.send(t, http.MethodPost, "/budget/recurring", body), http.StatusCreated)
}

func (f fixture) rules(t *testing.T) []recurring.Rule {
	t.Helper()
	return decode[struct {
		Items []recurring.Rule `json:"items"`
	}](t, f.send(t, http.MethodGet, "/budget/recurring", ""), http.StatusOK).Items
}

func (f fixture) pending(t *testing.T) []recurring.Pending {
	t.Helper()
	return decode[struct {
		Items []recurring.Pending `json:"items"`
	}](t, f.send(t, http.MethodGet, "/budget/recurring/pending", ""), http.StatusOK).Items
}

func (f fixture) pendingCount(t *testing.T, month string) int64 {
	t.Helper()
	return decode[struct {
		PendingRecurringCount int64 `json:"pending_recurring_count"`
	}](t, f.send(t, http.MethodGet, "/budget/months/"+month, ""), http.StatusOK).PendingRecurringCount
}

// occurrence is one stored occurrence, read straight from the database.
type occurrence struct {
	DueOn         string
	Status        string
	TransactionID uuid.NullUUID
}

// occurrences returns a rule's occurrences, oldest first.
func (f fixture) occurrences(t *testing.T, ruleID uuid.UUID) []occurrence {
	t.Helper()
	rows, err := f.srv.Pool.Query(t.Context(), `SELECT to_char(due_on, 'YYYY-MM-DD'), status::text, transaction_id
		FROM recurring_occurrences WHERE household_id = $1 AND rule_id = $2 ORDER BY due_on`, f.household, ruleID)
	if err != nil {
		t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (occurrence, error) {
		var o occurrence
		err := r.Scan(&o.DueOn, &o.Status, &o.TransactionID)
		return o, err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// summary writes occurrences as "2026-12-01 confirmed, ..." for easy
// comparison.
func summary(os []occurrence) string {
	parts := make([]string, len(os))
	for i, o := range os {
		parts[i] = o.DueOn + " " + o.Status
	}
	return strings.Join(parts, ", ")
}

// pendingID returns the id of a rule's pending occurrence due on date.
func (f fixture) pendingID(t *testing.T, ruleID uuid.UUID, date string) uuid.UUID {
	t.Helper()
	return f.queryID(t, `SELECT id FROM recurring_occurrences
		WHERE household_id = $1 AND rule_id = $2 AND due_on = $3 AND status = 'pending'`, f.household, ruleID, date)
}

// insertRule writes a rule straight to the database, without the API's
// generation on create, as if it existed before the job's last run.
func (f fixture) insertRule(t *testing.T, name string, amount int64, cat uuid.UUID, day int, mode, start string) uuid.UUID {
	t.Helper()
	return f.queryID(t, `INSERT INTO recurring_rules
		(household_id, name, amount_cents, category_id, account_id, cadence, day_of_month, mode, starts_on)
		VALUES ($1, $2, $3, $4, $5, 'monthly', $6, $7, $8) RETURNING id`,
		f.household, name, amount, cat, f.cash, day, mode, start)
}
