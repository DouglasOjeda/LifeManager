package transactions_test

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
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/transactions"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// today is the fixed "today" of every test server here: Tuesday,
// December 15, 2026, mid morning in Chicago.
var today = func() time.Time {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		panic(err)
	}
	return time.Date(2026, 12, 15, 10, 0, 0, 0, loc)
}()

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
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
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

// wantFields checks r is a 400 that names exactly the given fields.
func wantFields(t *testing.T, r response, fields ...string) {
	t.Helper()
	b := wantError(t, r, http.StatusBadRequest, "validation_failed")
	if len(b.Error.Fields) != len(fields) {
		t.Fatalf("fields = %v, want exactly %v", b.Error.Fields, fields)
	}
	for _, f := range fields {
		if _, ok := b.Error.Fields[f]; !ok {
			t.Fatalf("fields = %v, want %q among them", b.Error.Fields, f)
		}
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

// fixture is a logged in household with the default categories, its Cash
// account and an Amex card.
type fixture struct {
	srv       *testutil.TestServer
	cookie    *http.Cookie
	household uuid.UUID
	user      uuid.UUID
	cash      uuid.UUID
	amex      uuid.UUID
}

// newFixture logs in as a new household with role and seeds it the way
// lmctl create-user does, plus an Amex card.
func newFixture(t *testing.T, srv *testutil.TestServer, role store.HouseholdRole) fixture {
	t.Helper()
	f := fixture{srv: srv, cookie: testutil.LoginAs(t, srv, role)}
	r := send(t, srv, f.cookie, http.MethodGet, "/auth/me", "")
	me := decode[struct {
		User struct {
			ID uuid.UUID `json:"id"`
		} `json:"user"`
		Household struct {
			ID uuid.UUID `json:"id"`
		} `json:"household"`
	}](t, r, http.StatusOK)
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
	amex, err := store.New(srv.Pool).CreateFinancialAccount(t.Context(), store.CreateFinancialAccountParams{
		HouseholdID: f.household,
		Name:        "Amex",
		Type:        store.FinancialAccountTypeCreditCard,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.amex = amex.ID
	return f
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

// parent returns the id of the parent with slug.
func (f fixture) parent(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	return f.queryID(t, "SELECT id FROM categories WHERE household_id = $1 AND slug = $2", f.household, slug)
}

func (f fixture) send(t *testing.T, method, path, body string) response {
	t.Helper()
	return send(t, f.srv, f.cookie, method, path, body)
}

// create posts an entry and returns it.
func (f fixture) create(t *testing.T, body string) transactions.Transaction {
	t.Helper()
	return decode[transactions.Transaction](t, f.send(t, http.MethodPost, "/budget/transactions", body), http.StatusCreated)
}

// expense is the JSON for a $amount expense in cat on Cash, on date.
func expense(cat, account uuid.UUID, date string, cents int64) string {
	return fmt.Sprintf(`{"occurred_on":%q,"amount_cents":%d,"category_id":%q,"account_id":%q}`, date, cents, cat, account)
}

// insert writes an entry straight to the database, for setups the API
// cannot make (many rows, chosen created_at, a viewer's household).
// amount is signed, as stored.
func insert(t *testing.T, pool *pgxpool.Pool, household, cat, account uuid.UUID, date string, amount int64) uuid.UUID {
	t.Helper()
	d, err := time.Parse(time.DateOnly, date)
	if err != nil {
		t.Fatal(err)
	}
	id, err := store.New(pool).CreateTransaction(t.Context(), store.CreateTransactionParams{
		HouseholdID: household,
		OccurredOn:  pgtype.Date{Time: d, Valid: true},
		AmountCents: amount,
		CategoryID:  cat,
		AccountID:   account,
	})
	if err != nil {
		t.Fatalf("inserting transaction: %v", err)
	}
	return id
}

type listBody struct {
	Items              []transactions.Transaction `json:"items"`
	NextCursor         *string                    `json:"next_cursor"`
	TotalDisplayCents  int64                      `json:"total_display_cents"`
	TotalDiscountCents int64                      `json:"total_discount_cents"`
}

func (f fixture) list(t *testing.T, query string) listBody {
	t.Helper()
	b := decode[listBody](t, f.send(t, http.MethodGet, "/budget/transactions"+query, ""), http.StatusOK)
	if b.Items == nil {
		t.Fatalf("items is null, want an array")
	}
	return b
}

func ids(items []transactions.Transaction) []uuid.UUID {
	out := make([]uuid.UUID, len(items))
	for i, it := range items {
		out[i] = it.ID
	}
	return out
}
