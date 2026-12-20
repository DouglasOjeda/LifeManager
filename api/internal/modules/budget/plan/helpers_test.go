package plan_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/plan"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/testutil"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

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

// fixture is a logged in household with the default categories.
type fixture struct {
	srv       *testutil.TestServer
	cookie    *http.Cookie
	household uuid.UUID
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
	if err := categories.SeedDefaults(t.Context(), store.New(srv.Pool), f.household); err != nil {
		t.Fatalf("seeding categories: %v", err)
	}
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

func (f fixture) parent(t *testing.T, slug string) uuid.UUID {
	t.Helper()
	return f.queryID(t, "SELECT id FROM categories WHERE household_id = $1 AND slug = $2", f.household, slug)
}

func setPath(year int, cat uuid.UUID) string {
	return fmt.Sprintf("/budget/plans/%d/categories/%s", year, cat)
}

// put sets one subcategory's plan and expects a 200.
func (f fixture) put(t *testing.T, year int, cat uuid.UUID, body string) plan.Category {
	t.Helper()
	return decode[plan.Category](t, f.send(t, http.MethodPut, setPath(year, cat), body), http.StatusOK)
}

func (f fixture) get(t *testing.T, year int) plan.Plan {
	t.Helper()
	return decode[plan.Plan](t, f.send(t, http.MethodGet, fmt.Sprintf("/budget/plans/%d", year), ""), http.StatusOK)
}

func (f fixture) years(t *testing.T) []int {
	t.Helper()
	return decode[struct {
		Items []int `json:"items"`
	}](t, f.send(t, http.MethodGet, "/budget/plans/years", ""), http.StatusOK).Items
}

// setPeriod switches a subcategory between monthly and yearly planning.
func (f fixture) setPeriod(t *testing.T, cat uuid.UUID, period store.PlanPeriod) {
	t.Helper()
	r := f.send(t, http.MethodPatch, "/categories/"+cat.String(), fmt.Sprintf(`{"plan_period":%q}`, period))
	if r.Status != http.StatusOK {
		t.Fatalf("switching period: %d %s", r.Status, r.Body)
	}
}

// rows counts the stored rows of a subcategory for year, and how many of
// them have no month.
func (f fixture) rows(t *testing.T, year int, cat uuid.UUID) (total, yearly int) {
	t.Helper()
	err := f.srv.Pool.QueryRow(t.Context(),
		`SELECT count(*), count(*) FILTER (WHERE month IS NULL) FROM plan_amounts
		 WHERE household_id = $1 AND year = $2 AND category_id = $3`, f.household, year, cat).Scan(&total, &yearly)
	if err != nil {
		t.Fatal(err)
	}
	return total, yearly
}

// find returns the subcategory with id in p, or fails.
func find(t *testing.T, p plan.Plan, id uuid.UUID) plan.Category {
	t.Helper()
	for _, par := range p.Parents {
		for _, c := range par.Categories {
			if c.ID == id {
				return c
			}
		}
	}
	t.Fatalf("subcategory %s not in plan", id)
	return plan.Category{}
}

func has(p plan.Plan, id uuid.UUID) bool {
	for _, par := range p.Parents {
		for _, c := range par.Categories {
			if c.ID == id {
				return true
			}
		}
	}
	return false
}

func findParent(t *testing.T, p plan.Plan, slug string) plan.Parent {
	t.Helper()
	for _, par := range p.Parents {
		if par.Slug == slug {
			return par
		}
	}
	t.Fatalf("parent %s not in plan", slug)
	return plan.Parent{}
}

func every(v int64) [12]int64 {
	var m [12]int64
	for i := range m {
		m[i] = v
	}
	return m
}
