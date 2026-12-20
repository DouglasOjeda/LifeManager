package overview_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/overview"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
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

// today is the fixed "today" of most test servers here: Tuesday,
// December 15, 2026, mid morning in Chicago.
var today = time.Date(2026, 12, 15, 10, 0, 0, 0, chicago)

func newServer(t *testing.T) *testutil.TestServer {
	t.Helper()
	return testutil.NewTestServerWithClock(t, clock.Fixed(today))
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

// fixture is a logged in household with the default categories and its
// Cash account.
type fixture struct {
	srv       *testutil.TestServer
	cookie    *http.Cookie
	household uuid.UUID
	cash      uuid.UUID
}

func newFixture(t *testing.T, srv *testutil.TestServer, role store.HouseholdRole) fixture {
	t.Helper()
	f := fixture{srv: srv, cookie: testutil.LoginAs(t, srv, role)}
	me := decode[struct {
		Household struct {
			ID uuid.UUID `json:"id"`
		} `json:"household"`
	}](t, f.send(t, http.MethodGet, "/auth/me", ""), http.StatusOK)
	f.household = me.Household.ID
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

// cat returns the id of the subcategory name under the parent with slug.
func (f fixture) cat(t *testing.T, slug, name string) uuid.UUID {
	t.Helper()
	return f.queryID(t, `SELECT c.id FROM categories c
		JOIN categories p ON p.id = c.parent_id
		WHERE c.household_id = $1 AND p.slug = $2 AND c.name = $3`, f.household, slug, name)
}

// insert writes an entry straight to the database. amount is signed, as
// stored; original is the price before a discount, 0 for none.
func (f fixture) insert(t *testing.T, cat uuid.UUID, date string, amount, original int64) {
	t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.New(f.srv.Pool).CreateTransaction(t.Context(), store.CreateTransactionParams{
		HouseholdID:   f.household,
		OccurredOn:    pgtype.Date{Time: d, Valid: true},
		AmountCents:   amount,
		CategoryID:    cat,
		AccountID:     f.cash,
		OriginalCents: pgtype.Int8{Int64: original, Valid: original != 0},
	}); err != nil {
		t.Fatalf("inserting transaction: %v", err)
	}
}

// plan sets one subcategory's plan for year through the plan API.
func (f fixture) plan(t *testing.T, year int, cat uuid.UUID, body string) {
	t.Helper()
	r := f.send(t, http.MethodPut, fmt.Sprintf("/budget/plans/%d/categories/%s", year, cat), body)
	if r.Status != http.StatusOK {
		t.Fatalf("setting plan: %d %s", r.Status, r.Body)
	}
}

func (f fixture) post(t *testing.T, path, body string) {
	t.Helper()
	if r := f.send(t, http.MethodPost, path, body); r.Status != http.StatusOK {
		t.Fatalf("POST %s: %d %s", path, r.Status, r.Body)
	}
}

func (f fixture) patch(t *testing.T, path, body string) {
	t.Helper()
	if r := f.send(t, http.MethodPatch, path, body); r.Status != http.StatusOK {
		t.Fatalf("PATCH %s: %d %s", path, r.Status, r.Body)
	}
}

// month gets the overview of month and checks the rollups add up.
func (f fixture) month(t *testing.T, month string) overview.Month {
	t.Helper()
	m := decode[overview.Month](t, f.send(t, http.MethodGet, "/budget/months/"+month, ""), http.StatusOK)
	checkRollups(t, m)
	return m
}

// checkRollups checks every parent is the sum of its subcategories and
// spending is the sum of the parents, in every overview the tests read.
func checkRollups(t *testing.T, m overview.Month) {
	t.Helper()
	if m.Parents == nil || m.YearlyItems == nil {
		t.Fatalf("parents or yearly_items is null, want arrays")
	}
	var spending overview.Amounts
	for _, p := range m.Parents {
		var actual, planned int64
		empty := true
		for _, c := range p.Categories {
			actual += c.ActualCents
			planned += c.PlannedCents
			empty = empty && c.Empty
		}
		if p.ActualCents != actual || p.PlannedCents != planned {
			t.Errorf("%s: parent %d/%d, subcategories add up to %d/%d", p.Slug, p.ActualCents, p.PlannedCents, actual, planned)
		}
		if p.Empty != empty || p.Over != (p.ActualCents > p.PlannedCents) {
			t.Errorf("%s: empty %v over %v, want empty %v over %v", p.Slug, p.Empty, p.Over, empty, p.ActualCents > p.PlannedCents)
		}
		spending.ActualCents += p.ActualCents
		spending.PlannedCents += p.PlannedCents
	}
	if m.Spending != spending {
		t.Errorf("spending = %+v, parents add up to %+v", m.Spending, spending)
	}
}

func findParent(t *testing.T, m overview.Month, slug string) overview.Parent {
	t.Helper()
	for _, p := range m.Parents {
		if p.Slug == slug {
			return p
		}
	}
	t.Fatalf("parent %s not in %s", slug, m.Month)
	return overview.Parent{}
}

func findCat(t *testing.T, m overview.Month, id uuid.UUID) overview.Category {
	t.Helper()
	c, ok := lookupCat(m, id)
	if !ok {
		t.Fatalf("subcategory %s not in %s", id, m.Month)
	}
	return c
}

func lookupCat(m overview.Month, id uuid.UUID) (overview.Category, bool) {
	for _, p := range m.Parents {
		for _, c := range p.Categories {
			if c.ID == id {
				return c, true
			}
		}
	}
	return overview.Category{}, false
}

func findYearly(m overview.Month, id uuid.UUID) (overview.YearlyItem, bool) {
	for _, y := range m.YearlyItems {
		if y.ID == id {
			return y, true
		}
	}
	return overview.YearlyItem{}, false
}
