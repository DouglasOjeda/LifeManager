package categories_test

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/categories"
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

func wantCategory(t *testing.T, r response, status int) categories.Category {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d: %s", r.Status, status, r.Body)
	}
	var c categories.Category
	if err := json.Unmarshal([]byte(r.Body), &c); err != nil {
		t.Fatalf("decoding category %q: %v", r.Body, err)
	}
	return c
}

func tree(t *testing.T, srv *testutil.TestServer, cookie *http.Cookie, query string) []categories.Parent {
	t.Helper()
	r := send(t, srv, cookie, http.MethodGet, "/categories"+query, "")
	if r.Status != http.StatusOK {
		t.Fatalf("list status = %d: %s", r.Status, r.Body)
	}
	var b struct {
		Items []categories.Parent `json:"items"`
	}
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatal(err)
	}
	if b.Items == nil {
		t.Fatalf("items is null, want an array: %s", r.Body)
	}
	return b.Items
}

// parent returns the parent with slug from the tree.
func parent(t *testing.T, items []categories.Parent, slug string) categories.Parent {
	t.Helper()
	for _, p := range items {
		if p.Slug == slug {
			return p
		}
	}
	t.Fatalf("no parent %q in the tree", slug)
	return categories.Parent{}
}

// child returns the subcategory named name under p.
func child(t *testing.T, p categories.Parent, name string) categories.Subcategory {
	t.Helper()
	for _, c := range p.Children {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no subcategory %q under %s", name, p.Slug)
	return categories.Subcategory{}
}

func childNames(p categories.Parent) string {
	out := make([]string, len(p.Children))
	for i, c := range p.Children {
		out[i] = c.Name
	}
	return strings.Join(out, ",")
}

func create(t *testing.T, srv *testutil.TestServer, cookie *http.Cookie, body string) categories.Category {
	t.Helper()
	return wantCategory(t, send(t, srv, cookie, http.MethodPost, "/categories", body), http.StatusCreated)
}

// householdOf returns the household of the session, from /auth/me.
func householdOf(t *testing.T, srv *testutil.TestServer, cookie *http.Cookie) uuid.UUID {
	t.Helper()
	r := send(t, srv, cookie, http.MethodGet, "/auth/me", "")
	var b struct {
		Household struct {
			ID uuid.UUID `json:"id"`
		} `json:"household"`
	}
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil || r.Status != http.StatusOK {
		t.Fatalf("/auth/me = %d %s: %v", r.Status, r.Body, err)
	}
	return b.Household.ID
}

// loginSeeded logs in as a new household with role, with the default
// categories seeded the way lmctl create-user does.
func loginSeeded(t *testing.T, srv *testutil.TestServer, role store.HouseholdRole) *http.Cookie {
	t.Helper()
	cookie := testutil.LoginAs(t, srv, role)
	seed(t, srv.Pool, householdOf(t, srv, cookie))
	return cookie
}

func TestCategoriesTree(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)

	// A household with nothing seeded has an empty list, not null.
	empty := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)
	if got := tree(t, srv, empty, ""); len(got) != 0 {
		t.Errorf("unseeded tree = %+v, want empty", got)
	}

	owner := loginSeeded(t, srv, store.HouseholdRoleOwner)
	items := tree(t, srv, owner, "")
	if len(items) != 11 {
		t.Fatalf("%d parents, want 11", len(items))
	}
	food := parent(t, items, "food")
	coffee := child(t, food, "Coffee")

	// The response has exactly the documented fields.
	r := send(t, srv, owner, http.MethodGet, "/categories", "")
	var raw struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal([]byte(r.Body), &raw); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(slices.Sorted(maps.Keys(raw.Items[0])), ","), "children,id,kind,name,slug,sort_order"; got != want {
		t.Errorf("parent keys = %s, want %s", got, want)
	}
	var kids []map[string]json.RawMessage
	if err := json.Unmarshal(raw.Items[0]["children"], &kids); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(slices.Sorted(maps.Keys(kids[0])), ","), "archived,id,kind,name,plan_period,sort_order"; got != want {
		t.Errorf("child keys = %s, want %s", got, want)
	}

	// Archived subcategories only show with include_archived.
	wantCategory(t, send(t, srv, owner, http.MethodPost, "/categories/"+coffee.ID.String()+"/archive", ""), http.StatusOK)
	if got := childNames(parent(t, tree(t, srv, owner, ""), "food")); got != "Groceries,Restaurants" {
		t.Errorf("food after archive = %s, want Groceries,Restaurants", got)
	}
	for _, q := range []string{"?include_archived=true", "?include_archived=1"} {
		food := parent(t, tree(t, srv, owner, q), "food")
		if got := childNames(food); got != "Groceries,Restaurants,Coffee" {
			t.Errorf("food%s = %s, want Groceries,Restaurants,Coffee", q, got)
		}
		if !child(t, food, "Coffee").Archived {
			t.Errorf("Coffee%s is not marked archived", q)
		}
	}
	if got := len(tree(t, srv, owner, "?include_archived=false")); got != 11 {
		t.Errorf("include_archived=false has %d parents, want 11", got)
	}
}

func TestCategoriesCreate(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := loginSeeded(t, srv, store.HouseholdRoleOwner)
	items := tree(t, srv, owner, "")
	food := parent(t, items, "food")
	income := parent(t, items, "income")

	// New subcategories go after the parent's others, monthly by default.
	costco := create(t, srv, owner, `{"name":"  Costco  ","parent_id":"`+food.ID.String()+`"}`)
	if costco.Name != "Costco" || costco.ParentID == nil || *costco.ParentID != food.ID || costco.Slug != nil ||
		costco.Kind != store.CategoryKindExpense || costco.PlanPeriod == nil || *costco.PlanPeriod != store.PlanPeriodMonthly ||
		costco.SortOrder != 3 || costco.Archived || costco.ID == uuid.Nil {
		t.Errorf("created = %+v", costco)
	}
	r := send(t, srv, owner, http.MethodPost, "/categories", `{"name":"Costco Membership","parent_id":"`+food.ID.String()+`","plan_period":"yearly"}`)
	membership := wantCategory(t, r, http.StatusCreated)
	if *membership.PlanPeriod != store.PlanPeriodYearly || membership.SortOrder != 4 {
		t.Errorf("created = %+v", membership)
	}
	// The response has exactly the documented fields.
	want := `{"id":"` + membership.ID.String() + `","parent_id":"` + food.ID.String() + `","slug":null,"name":"Costco Membership","kind":"expense","plan_period":"yearly","sort_order":4,"archived":false}`
	if strings.TrimSpace(r.Body) != want {
		t.Errorf("create body = %s, want %s", r.Body, want)
	}
	if got := childNames(parent(t, tree(t, srv, owner, ""), "food")); got != "Groceries,Restaurants,Coffee,Costco,Costco Membership" {
		t.Errorf("food = %s", got)
	}

	// Kind is copied from the parent.
	bonus := create(t, srv, owner, `{"name":"Bonus","parent_id":"`+income.ID.String()+`"}`)
	if bonus.Kind != store.CategoryKindIncome {
		t.Errorf("bonus kind = %s, want income", bonus.Kind)
	}

	// No parent_id would make a parent: refused.
	b := wantError(t, send(t, srv, owner, http.MethodPost, "/categories", `{"name":"Pets"}`), http.StatusBadRequest, "validation_failed")
	if b.Error.Fields["parent_id"] == "" {
		t.Errorf("fields = %v, want parent_id", b.Error.Fields)
	}
	// A subcategory cannot hold subcategories.
	b = wantError(t, send(t, srv, owner, http.MethodPost, "/categories", `{"name":"Bulk","parent_id":"`+costco.ID.String()+`"}`), http.StatusBadRequest, "validation_failed")
	if b.Error.Fields["parent_id"] == "" {
		t.Errorf("fields = %v, want parent_id", b.Error.Fields)
	}
	// Clients do not send kind.
	b = wantError(t, send(t, srv, owner, http.MethodPost, "/categories", `{"name":"Tips","parent_id":"`+income.ID.String()+`","kind":"expense"}`), http.StatusBadRequest, "validation_failed")
	if b.Error.Fields["kind"] == "" {
		t.Errorf("fields = %v, want kind", b.Error.Fields)
	}

	if n := countRows(t, srv.Pool, "SELECT count(*) FROM categories WHERE parent_id IS NULL"); n != 11 {
		t.Errorf("%d parents after the refused creates, want 11", n)
	}
}

func TestCategoriesEditParent(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := loginSeeded(t, srv, store.HouseholdRoleOwner)
	food := parent(t, tree(t, srv, owner, ""), "food")
	path := "/categories/" + food.ID.String()

	// Rename and reorder.
	r := send(t, srv, owner, http.MethodPatch, path, `{"name":" Groceries and Dining ","sort_order":-1}`)
	got := wantCategory(t, r, http.StatusOK)
	if got.Name != "Groceries and Dining" || got.SortOrder != -1 || got.Slug == nil || *got.Slug != "food" || got.ParentID != nil || got.PlanPeriod != nil {
		t.Errorf("patched parent = %+v", got)
	}
	want := `{"id":"` + food.ID.String() + `","parent_id":null,"slug":"food","name":"Groceries and Dining","kind":"expense","plan_period":null,"sort_order":-1,"archived":false}`
	if strings.TrimSpace(r.Body) != want {
		t.Errorf("patch body = %s, want %s", r.Body, want)
	}
	items := tree(t, srv, owner, "")
	if items[0].Slug != "food" || items[0].Name != "Groceries and Dining" || childNames(items[0]) != "Groceries,Restaurants,Coffee" {
		t.Errorf("first parent = %+v, want the renamed food first with its children", items[0])
	}

	// Two parents cannot share a name (case and spaces do not count), but a
	// parent can take its own name in another case.
	housing := parent(t, items, "housing")
	b := wantError(t, send(t, srv, owner, http.MethodPatch, "/categories/"+housing.ID.String(), `{"name":" groceries AND dining "}`), http.StatusConflict, "conflict")
	if b.Error.Message != "a parent category with this name already exists" {
		t.Errorf("message = %q", b.Error.Message)
	}
	wantCategory(t, send(t, srv, owner, http.MethodPatch, path, `{"name":"GROCERIES AND DINING"}`), http.StatusOK)
	wantCategory(t, send(t, srv, owner, http.MethodPatch, path, `{"name":"Groceries and Dining"}`), http.StatusOK)
	// The same parent name in another household is fine.
	other := loginSeeded(t, srv, store.HouseholdRoleOwner)
	otherHousing := parent(t, tree(t, srv, other, ""), "housing")
	wantCategory(t, send(t, srv, other, http.MethodPatch, "/categories/"+otherHousing.ID.String(), `{"name":"Groceries and Dining"}`), http.StatusOK)

	// A parent cannot move, have a plan period, be archived or unarchived.
	for _, tt := range []struct{ body, field string }{
		{`{"parent_id":"` + housing.ID.String() + `"}`, "parent_id"},
		{`{"plan_period":"yearly"}`, "plan_period"},
	} {
		b := wantError(t, send(t, srv, owner, http.MethodPatch, path, tt.body), http.StatusBadRequest, "validation_failed")
		if b.Error.Fields[tt.field] == "" {
			t.Errorf("%s: fields = %v, want %s", tt.body, b.Error.Fields, tt.field)
		}
	}
	wantError(t, send(t, srv, owner, http.MethodPost, path+"/archive", ""), http.StatusBadRequest, "validation_failed")
	wantError(t, send(t, srv, owner, http.MethodPost, path+"/unarchive", ""), http.StatusBadRequest, "validation_failed")

	// None of that changed it, and there is no route to delete it.
	wantError(t, send(t, srv, owner, http.MethodDelete, path, ""), http.StatusMethodNotAllowed, "method_not_allowed")
	if got := parent(t, tree(t, srv, owner, "?include_archived=true"), "food"); got.Name != "Groceries and Dining" || got.SortOrder != -1 {
		t.Errorf("food after refused changes = %+v", got)
	}
}

func TestCategoriesEditSubcategory(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	editor := loginSeeded(t, srv, store.HouseholdRoleEditor)
	items := tree(t, srv, editor, "")
	food := parent(t, items, "food")
	entertainment := parent(t, items, "entertainment")
	income := parent(t, items, "income")
	coffee := child(t, food, "Coffee")
	path := "/categories/" + coffee.ID.String()

	got := wantCategory(t, send(t, srv, editor, http.MethodPatch, path, `{"name":"Coffee Shops","plan_period":"yearly","sort_order":-5}`), http.StatusOK)
	if got.Name != "Coffee Shops" || *got.PlanPeriod != store.PlanPeriodYearly || got.SortOrder != -5 || *got.ParentID != food.ID {
		t.Errorf("patched = %+v", got)
	}
	if got := childNames(parent(t, tree(t, srv, editor, ""), "food")); got != "Coffee Shops,Groceries,Restaurants" {
		t.Errorf("food = %s", got)
	}

	// An empty PATCH changes nothing.
	if again := wantCategory(t, send(t, srv, editor, http.MethodPatch, path, `{}`), http.StatusOK); !reflect.DeepEqual(again, got) {
		t.Errorf("empty patch = %+v, want %+v", again, got)
	}

	// Move to another parent of the same kind.
	moved := wantCategory(t, send(t, srv, editor, http.MethodPatch, path, `{"parent_id":"`+entertainment.ID.String()+`"}`), http.StatusOK)
	if *moved.ParentID != entertainment.ID || moved.Name != "Coffee Shops" || moved.Kind != store.CategoryKindExpense {
		t.Errorf("moved = %+v", moved)
	}
	items = tree(t, srv, editor, "")
	if got := childNames(parent(t, items, "food")); got != "Groceries,Restaurants" {
		t.Errorf("food after move = %s", got)
	}
	child(t, parent(t, items, "entertainment"), "Coffee Shops")

	// Not to a parent of the other kind.
	b := wantError(t, send(t, srv, editor, http.MethodPatch, path, `{"parent_id":"`+income.ID.String()+`"}`), http.StatusBadRequest, "validation_failed")
	if b.Error.Fields["parent_id"] == "" {
		t.Errorf("fields = %v, want parent_id", b.Error.Fields)
	}
	// Nor under a subcategory, nor under itself.
	groceries := child(t, food, "Groceries")
	for _, id := range []uuid.UUID{groceries.ID, coffee.ID} {
		b := wantError(t, send(t, srv, editor, http.MethodPatch, path, `{"parent_id":"`+id.String()+`"}`), http.StatusBadRequest, "validation_failed")
		if b.Error.Fields["parent_id"] == "" {
			t.Errorf("fields = %v, want parent_id", b.Error.Fields)
		}
	}
	if got := child(t, parent(t, tree(t, srv, editor, ""), "entertainment"), "Coffee Shops"); got.Kind != store.CategoryKindExpense {
		t.Errorf("after refused moves = %+v", got)
	}

	// Archive, twice is fine, then unarchive.
	archived := wantCategory(t, send(t, srv, editor, http.MethodPost, path+"/archive", ""), http.StatusOK)
	if !archived.Archived {
		t.Errorf("archived = %+v", archived)
	}
	wantCategory(t, send(t, srv, editor, http.MethodPost, path+"/archive", ""), http.StatusOK)
	if unarchived := wantCategory(t, send(t, srv, editor, http.MethodPost, path+"/unarchive", ""), http.StatusOK); unarchived.Archived {
		t.Errorf("unarchived = %+v", unarchived)
	}
}

func TestCategoriesDuplicateName(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := loginSeeded(t, srv, store.HouseholdRoleOwner)
	items := tree(t, srv, owner, "")
	food := parent(t, items, "food")
	entertainment := parent(t, items, "entertainment")
	coffee := child(t, food, "Coffee")
	groceries := child(t, food, "Groceries")

	// Case and surrounding spaces do not make a name different.
	wantError(t, send(t, srv, owner, http.MethodPost, "/categories", `{"name":" coffee ","parent_id":"`+food.ID.String()+`"}`), http.StatusConflict, "conflict")
	wantError(t, send(t, srv, owner, http.MethodPatch, "/categories/"+groceries.ID.String(), `{"name":"COFFEE"}`), http.StatusConflict, "conflict")
	// Renaming a subcategory to its own name in another case is fine.
	wantCategory(t, send(t, srv, owner, http.MethodPatch, "/categories/"+coffee.ID.String(), `{"name":"COFFEE"}`), http.StatusOK)

	// The same name under a different parent is fine, but moving into a
	// parent that already has it is a conflict.
	other := create(t, srv, owner, `{"name":"Coffee","parent_id":"`+entertainment.ID.String()+`"}`)
	wantError(t, send(t, srv, owner, http.MethodPatch, "/categories/"+other.ID.String(), `{"parent_id":"`+food.ID.String()+`"}`), http.StatusConflict, "conflict")

	// Once archived, the name is free again.
	wantCategory(t, send(t, srv, owner, http.MethodPost, "/categories/"+coffee.ID.String()+"/archive", ""), http.StatusOK)
	newCoffee := create(t, srv, owner, `{"name":"Coffee","parent_id":"`+food.ID.String()+`"}`)
	if newCoffee.ID == coffee.ID {
		t.Fatal("got the archived subcategory back, want a new one")
	}

	// Unarchiving into a name now in use is a conflict, and leaves it
	// archived.
	wantError(t, send(t, srv, owner, http.MethodPost, "/categories/"+coffee.ID.String()+"/unarchive", ""), http.StatusConflict, "conflict")
	if got := child(t, parent(t, tree(t, srv, owner, "?include_archived=true"), "food"), "COFFEE"); !got.Archived {
		t.Errorf("after failed unarchive = %+v, want still archived", got)
	}

	// The same name in another household is fine.
	b := loginSeeded(t, srv, store.HouseholdRoleOwner)
	bFood := parent(t, tree(t, srv, b, ""), "food")
	create(t, srv, b, `{"name":"Costco","parent_id":"`+bFood.ID.String()+`"}`)
	create(t, srv, owner, `{"name":"Costco","parent_id":"`+food.ID.String()+`"}`)
}

func TestCategoriesValidation(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := loginSeeded(t, srv, store.HouseholdRoleOwner)
	before := tree(t, srv, owner, "?include_archived=true")
	food := parent(t, before, "food")
	foodID := food.ID.String()
	sub := "/categories/" + child(t, food, "Coffee").ID.String()
	par := "/categories/" + foodID

	long := strings.Repeat("é", 41)
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantFields []string // nil: a 400 with no fields (body is not JSON)
	}{
		{"create empty", http.MethodPost, "/categories", `{}`, []string{"name", "parent_id"}},
		{"create blank name", http.MethodPost, "/categories", `{"name":"  ","parent_id":"` + foodID + `"}`, []string{"name"}},
		{"create long name", http.MethodPost, "/categories", `{"name":"` + long + `","parent_id":"` + foodID + `"}`, []string{"name"}},
		{"create bad plan_period", http.MethodPost, "/categories", `{"name":"X","parent_id":"` + foodID + `","plan_period":"weekly"}`, []string{"plan_period"}},
		{"create unknown parent", http.MethodPost, "/categories", `{"name":"X","parent_id":"` + uuid.NewString() + `"}`, []string{"parent_id"}},
		{"create everything bad", http.MethodPost, "/categories", `{"name":"","parent_id":"` + uuid.NewString() + `","plan_period":"x"}`, []string{"name", "parent_id", "plan_period"}},
		{"create malformed parent_id", http.MethodPost, "/categories", `{"name":"X","parent_id":"food"}`, []string{"parent_id"}},
		{"create slug", http.MethodPost, "/categories", `{"name":"X","slug":"pets"}`, []string{"slug"}},
		{"create not json", http.MethodPost, "/categories", `nope`, nil},
		{"create no body", http.MethodPost, "/categories", ``, nil},
		{"patch blank name", http.MethodPatch, sub, `{"name":" "}`, []string{"name"}},
		{"patch long name", http.MethodPatch, par, `{"name":"` + long + `"}`, []string{"name"}},
		{"patch null name", http.MethodPatch, sub, `{"name":null}`, []string{"name"}},
		{"patch null parent_id", http.MethodPatch, sub, `{"parent_id":null}`, []string{"parent_id"}},
		{"patch null plan_period", http.MethodPatch, sub, `{"plan_period":null}`, []string{"plan_period"}},
		{"patch null sort_order", http.MethodPatch, sub, `{"sort_order":null}`, []string{"sort_order"}},
		{"patch bad plan_period", http.MethodPatch, sub, `{"plan_period":"weekly"}`, []string{"plan_period"}},
		{"patch malformed parent_id", http.MethodPatch, sub, `{"parent_id":"food"}`, []string{"parent_id"}},
		{"patch empty parent_id", http.MethodPatch, sub, `{"parent_id":""}`, []string{"parent_id"}},
		{"patch unknown parent", http.MethodPatch, sub, `{"parent_id":"` + uuid.NewString() + `"}`, []string{"parent_id"}},
		{"patch sort_order string", http.MethodPatch, sub, `{"sort_order":"1"}`, []string{"sort_order"}},
		{"patch sort_order too big", http.MethodPatch, sub, `{"sort_order":3000000000}`, []string{"sort_order"}},
		{"patch kind", http.MethodPatch, sub, `{"kind":"income"}`, []string{"kind"}},
		{"patch slug", http.MethodPatch, par, `{"slug":"groceries"}`, []string{"slug"}},
		{"list bad include_archived", http.MethodGet, "/categories?include_archived=maybe", ``, []string{"include_archived"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := wantError(t, send(t, srv, owner, tt.method, tt.path, tt.body), http.StatusBadRequest, "validation_failed")
			if len(b.Error.Fields) != len(tt.wantFields) {
				t.Errorf("fields = %v, want %v", b.Error.Fields, tt.wantFields)
			}
			for _, f := range tt.wantFields {
				if b.Error.Fields[f] == "" {
					t.Errorf("fields = %v, want one for %s", b.Error.Fields, f)
				}
			}
		})
	}

	// A wrong type inside a PATCH field names the field.
	b := wantError(t, send(t, srv, owner, http.MethodPatch, sub, `{"sort_order":3000000000}`), http.StatusBadRequest, "validation_failed")
	if b.Error.Message != "sort_order has the wrong type" {
		t.Errorf("message = %q, want it to name sort_order", b.Error.Message)
	}

	// Nothing above changed the tree.
	if got := tree(t, srv, owner, "?include_archived=true"); !reflect.DeepEqual(got, before) {
		t.Errorf("after bad requests tree = %+v, want %+v", got, before)
	}

	// Exactly 40 characters is fine.
	create(t, srv, owner, `{"name":"`+strings.Repeat("é", 40)+`","parent_id":"`+foodID+`"}`)
}

func TestCategoriesCrossHousehold(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	a := loginSeeded(t, srv, store.HouseholdRoleOwner)
	b := loginSeeded(t, srv, store.HouseholdRoleOwner)

	aTree := tree(t, srv, a, "")
	aFood := parent(t, aTree, "food")
	aSub := create(t, srv, a, `{"name":"A Costco","parent_id":"`+aFood.ID.String()+`"}`)
	bFood := parent(t, tree(t, srv, b, ""), "food")
	bSub := create(t, srv, b, `{"name":"B Costco","parent_id":"`+bFood.ID.String()+`"}`)

	for _, id := range []uuid.UUID{aSub.ID, aFood.ID} {
		path := "/categories/" + id.String()
		for _, tt := range []struct{ method, path, body string }{
			{http.MethodPatch, path, `{"name":"Stolen"}`},
			{http.MethodPost, path + "/archive", ""},
			{http.MethodPost, path + "/unarchive", ""},
		} {
			wantError(t, send(t, srv, b, tt.method, tt.path, tt.body), http.StatusNotFound, "not_found")
		}
	}

	// B cannot put a subcategory under A's parent, or move one there.
	for _, tt := range []struct{ method, path, body string }{
		{http.MethodPost, "/categories", `{"name":"Sneaky","parent_id":"` + aFood.ID.String() + `"}`},
		{http.MethodPatch, "/categories/" + bSub.ID.String(), `{"parent_id":"` + aFood.ID.String() + `"}`},
	} {
		r := wantError(t, send(t, srv, b, tt.method, tt.path, tt.body), http.StatusBadRequest, "validation_failed")
		if r.Error.Fields["parent_id"] == "" {
			t.Errorf("fields = %v, want parent_id", r.Error.Fields)
		}
	}

	// Lists never cross.
	for _, q := range []string{"", "?include_archived=true"} {
		for _, p := range tree(t, srv, b, q) {
			if p.ID == aFood.ID {
				t.Errorf("B's tree%s has A's parent", q)
			}
			for _, c := range p.Children {
				if c.ID == aSub.ID || c.Name == "A Costco" {
					t.Errorf("B's tree%s has A's subcategory", q)
				}
			}
		}
	}

	// A's tree is untouched, archived subcategories included.
	wantCategory(t, send(t, srv, a, http.MethodPost, "/categories/"+aSub.ID.String()+"/archive", ""), http.StatusOK)
	wantError(t, send(t, srv, b, http.MethodPost, "/categories/"+aSub.ID.String()+"/unarchive", ""), http.StatusNotFound, "not_found")
	aAfter := tree(t, srv, a, "?include_archived=true")
	if got := child(t, parent(t, aAfter, "food"), "A Costco"); !got.Archived {
		t.Errorf("B unarchived A's subcategory: %+v", got)
	}
	if got := parent(t, aAfter, "food"); got.Name != "Food" {
		t.Errorf("A's food = %+v", got)
	}

	// Unknown and malformed ids are 404 too.
	wantError(t, send(t, srv, a, http.MethodPatch, "/categories/"+uuid.NewString(), `{"name":"X"}`), http.StatusNotFound, "not_found")
	wantError(t, send(t, srv, a, http.MethodPost, "/categories/"+uuid.NewString()+"/archive", ""), http.StatusNotFound, "not_found")
	wantError(t, send(t, srv, a, http.MethodPatch, "/categories/not-a-uuid", `{"name":"X"}`), http.StatusNotFound, "not_found")
}

func TestCategoriesViewer(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	viewer := loginSeeded(t, srv, store.HouseholdRoleViewer)

	before := tree(t, srv, viewer, "")
	food := parent(t, before, "food")
	sub := "/categories/" + child(t, food, "Coffee").ID.String()
	par := "/categories/" + food.ID.String()

	for _, tt := range []struct{ method, path, body string }{
		{http.MethodPost, "/categories", `{"name":"Costco","parent_id":"` + food.ID.String() + `"}`},
		{http.MethodPatch, sub, `{"name":"Renamed"}`},
		{http.MethodPatch, par, `{"name":"Renamed"}`},
		{http.MethodPost, sub + "/archive", ""},
		{http.MethodPost, sub + "/unarchive", ""},
	} {
		wantError(t, send(t, srv, viewer, tt.method, tt.path, tt.body), http.StatusForbidden, "forbidden")
	}

	if got := tree(t, srv, viewer, "?include_archived=true"); !reflect.DeepEqual(got, before) {
		t.Errorf("after viewer writes tree = %+v, want unchanged %+v", got, before)
	}
}

func TestCategoriesNeedSession(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	id := uuid.NewString()
	for _, tt := range []struct{ method, path, body string }{
		{http.MethodGet, "/categories", ""},
		{http.MethodPost, "/categories", `{"name":"X","parent_id":"` + id + `"}`},
		{http.MethodPatch, "/categories/" + id, `{"name":"X"}`},
		{http.MethodPost, "/categories/" + id + "/archive", ""},
		{http.MethodPost, "/categories/" + id + "/unarchive", ""},
	} {
		wantError(t, send(t, srv, nil, tt.method, tt.path, tt.body), http.StatusUnauthorized, "unauthenticated")
	}
}
