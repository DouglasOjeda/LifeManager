package accounts_test

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/accounts"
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

func wantAccount(t *testing.T, r response, status int) accounts.Account {
	t.Helper()
	if r.Status != status {
		t.Fatalf("status = %d, want %d: %s", r.Status, status, r.Body)
	}
	var a accounts.Account
	if err := json.Unmarshal([]byte(r.Body), &a); err != nil {
		t.Fatalf("decoding account %q: %v", r.Body, err)
	}
	return a
}

func list(t *testing.T, srv *testutil.TestServer, cookie *http.Cookie, query string) []accounts.Account {
	t.Helper()
	r := send(t, srv, cookie, http.MethodGet, "/accounts"+query, "")
	if r.Status != http.StatusOK {
		t.Fatalf("list status = %d: %s", r.Status, r.Body)
	}
	var b struct {
		Items []accounts.Account `json:"items"`
	}
	if err := json.Unmarshal([]byte(r.Body), &b); err != nil {
		t.Fatal(err)
	}
	if b.Items == nil {
		t.Fatalf("items is null, want an array: %s", r.Body)
	}
	return b.Items
}

func names(as []accounts.Account) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.Name
	}
	return out
}

func create(t *testing.T, srv *testutil.TestServer, cookie *http.Cookie, body string) accounts.Account {
	t.Helper()
	return wantAccount(t, send(t, srv, cookie, http.MethodPost, "/accounts", body), http.StatusCreated)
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

func TestAccountsCRUD(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)

	if got := list(t, srv, owner, ""); len(got) != 0 {
		t.Fatalf("new household list = %v, want empty", names(got))
	}

	amex := create(t, srv, owner, `{"name":"  Amex  ","type":"credit_card","last4":"1234"}`)
	if amex.Name != "Amex" || amex.Type != "credit_card" || amex.Last4 == nil || *amex.Last4 != "1234" ||
		amex.SortOrder != 0 || amex.Archived || amex.ID == uuid.Nil {
		t.Errorf("created = %+v", amex)
	}
	cash := create(t, srv, owner, `{"name":"Cash","type":"cash"}`)
	if cash.Last4 != nil {
		t.Errorf("cash last4 = %q, want null", *cash.Last4)
	}
	// The response has exactly the documented fields.
	r := send(t, srv, owner, http.MethodGet, "/accounts/"+cash.ID.String(), "")
	if want := `{"id":"` + cash.ID.String() + `","name":"Cash","type":"cash","last4":null,"sort_order":0,"archived":false}`; strings.TrimSpace(r.Body) != want {
		t.Errorf("get body = %s, want %s", r.Body, want)
	}

	if got := wantAccount(t, send(t, srv, owner, http.MethodGet, "/accounts/"+amex.ID.String(), ""), http.StatusOK); !reflect.DeepEqual(got, amex) {
		t.Errorf("get = %+v, want %+v", got, amex)
	}

	// PATCH changes only what is sent.
	patched := wantAccount(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+amex.ID.String(),
		`{"name":"Amex Gold","sort_order":-1}`), http.StatusOK)
	if patched.Name != "Amex Gold" || patched.SortOrder != -1 || patched.Type != "credit_card" || patched.Last4 == nil || *patched.Last4 != "1234" {
		t.Errorf("patched = %+v", patched)
	}
	patched = wantAccount(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+amex.ID.String(),
		`{"type":"other","last4":"9876"}`), http.StatusOK)
	if patched.Name != "Amex Gold" || patched.Type != "other" || *patched.Last4 != "9876" {
		t.Errorf("patched = %+v", patched)
	}
	// last4 null and "" both clear it.
	for _, body := range []string{`{"last4":null}`, `{"last4":""}`} {
		set := wantAccount(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+amex.ID.String(), `{"last4":"1111"}`), http.StatusOK)
		if set.Last4 == nil {
			t.Fatalf("set last4 = %+v", set)
		}
		cleared := wantAccount(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+amex.ID.String(), body), http.StatusOK)
		if cleared.Last4 != nil {
			t.Errorf("after %s last4 = %q, want null", body, *cleared.Last4)
		}
	}
	// An empty PATCH changes nothing.
	if got := wantAccount(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+cash.ID.String(), `{}`), http.StatusOK); !reflect.DeepEqual(got, cash) {
		t.Errorf("empty patch = %+v, want %+v", got, cash)
	}

	// Sorted by sort_order, then name.
	create(t, srv, owner, `{"name":"Chase Checking","type":"checking"}`)
	create(t, srv, owner, `{"name":"ally savings","type":"savings"}`)
	if got, want := strings.Join(names(list(t, srv, owner, "")), ","), "Amex Gold,ally savings,Cash,Chase Checking"; got != want {
		t.Errorf("list order = %s, want %s", got, want)
	}

	// Archive hides it from the default list only.
	archived := wantAccount(t, send(t, srv, owner, http.MethodPost, "/accounts/"+cash.ID.String()+"/archive", ""), http.StatusOK)
	if !archived.Archived {
		t.Errorf("archived = %+v", archived)
	}
	wantAccount(t, send(t, srv, owner, http.MethodPost, "/accounts/"+cash.ID.String()+"/archive", ""), http.StatusOK) // twice is fine
	if got, want := strings.Join(names(list(t, srv, owner, "")), ","), "Amex Gold,ally savings,Chase Checking"; got != want {
		t.Errorf("list after archive = %s, want %s", got, want)
	}
	if got, want := strings.Join(names(list(t, srv, owner, "?include_archived=true")), ","), "Amex Gold,ally savings,Cash,Chase Checking"; got != want {
		t.Errorf("list with archived = %s, want %s", got, want)
	}
	if got := wantAccount(t, send(t, srv, owner, http.MethodGet, "/accounts/"+cash.ID.String(), ""), http.StatusOK); !got.Archived {
		t.Errorf("get archived = %+v", got)
	}

	unarchived := wantAccount(t, send(t, srv, owner, http.MethodPost, "/accounts/"+cash.ID.String()+"/unarchive", ""), http.StatusOK)
	if unarchived.Archived {
		t.Errorf("unarchived = %+v", unarchived)
	}
	if got := len(list(t, srv, owner, "")); got != 4 {
		t.Errorf("list after unarchive has %d accounts, want 4", got)
	}
}

func TestAccountsEditorCanWrite(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	editor := testutil.LoginAs(t, srv, store.HouseholdRoleEditor)

	a := create(t, srv, editor, `{"name":"Chase","type":"checking"}`)
	wantAccount(t, send(t, srv, editor, http.MethodPatch, "/accounts/"+a.ID.String(), `{"name":"Chase Checking"}`), http.StatusOK)
	wantAccount(t, send(t, srv, editor, http.MethodPost, "/accounts/"+a.ID.String()+"/archive", ""), http.StatusOK)
	wantAccount(t, send(t, srv, editor, http.MethodPost, "/accounts/"+a.ID.String()+"/unarchive", ""), http.StatusOK)
}

func TestAccountsValidation(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)
	a := create(t, srv, owner, `{"name":"Amex","type":"credit_card"}`)
	path := "/accounts/" + a.ID.String()

	long := strings.Repeat("é", 61)
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		wantFields []string // nil: a 400 with no fields (body is not JSON)
	}{
		{"create empty", http.MethodPost, "/accounts", `{}`, []string{"name", "type"}},
		{"create blank name", http.MethodPost, "/accounts", `{"name":"   ","type":"cash"}`, []string{"name"}},
		{"create long name", http.MethodPost, "/accounts", `{"name":"` + long + `","type":"cash"}`, []string{"name"}},
		{"create bad type", http.MethodPost, "/accounts", `{"name":"X","type":"brokerage"}`, []string{"type"}},
		{"create short last4", http.MethodPost, "/accounts", `{"name":"X","type":"cash","last4":"123"}`, []string{"last4"}},
		{"create letters last4", http.MethodPost, "/accounts", `{"name":"X","type":"cash","last4":"12a4"}`, []string{"last4"}},
		{"create long last4", http.MethodPost, "/accounts", `{"name":"X","type":"cash","last4":"4111111111111111"}`, []string{"last4"}},
		{"create everything bad", http.MethodPost, "/accounts", `{"name":"","type":"x","last4":"1"}`, []string{"name", "type", "last4"}},
		{"create unknown field", http.MethodPost, "/accounts", `{"name":"X","type":"cash","balance_cents":100}`, []string{"balance_cents"}},
		{"create not json", http.MethodPost, "/accounts", `nope`, nil},
		{"create no body", http.MethodPost, "/accounts", ``, nil},
		{"patch blank name", http.MethodPatch, path, `{"name":" "}`, []string{"name"}},
		{"patch null name", http.MethodPatch, path, `{"name":null}`, []string{"name"}},
		{"patch null type", http.MethodPatch, path, `{"type":null}`, []string{"type"}},
		{"patch empty type", http.MethodPatch, path, `{"type":""}`, []string{"type"}},
		{"patch bad type", http.MethodPatch, path, `{"type":"loan"}`, []string{"type"}},
		{"patch bad last4", http.MethodPatch, path, `{"last4":"12345"}`, []string{"last4"}},
		{"patch null sort_order", http.MethodPatch, path, `{"sort_order":null}`, []string{"sort_order"}},
		{"patch sort_order string", http.MethodPatch, path, `{"sort_order":"1"}`, []string{"sort_order"}},
		{"patch sort_order too big", http.MethodPatch, path, `{"sort_order":3000000000}`, []string{"sort_order"}},
		{"patch unknown field", http.MethodPatch, path, `{"household_id":"` + uuid.NewString() + `"}`, []string{"household_id"}},
		{"list bad include_archived", http.MethodGet, "/accounts?include_archived=maybe", ``, []string{"include_archived"}},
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

	// Nothing above changed the account or created another.
	if got := list(t, srv, owner, "?include_archived=true"); len(got) != 1 || !reflect.DeepEqual(got[0], a) {
		t.Errorf("after bad requests list = %+v, want only %+v", got, a)
	}

	// Exactly 60 characters is fine.
	create(t, srv, owner, `{"name":"`+strings.Repeat("é", 60)+`","type":"other"}`)
}

func TestAccountsDuplicateName(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	owner := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)

	amex := create(t, srv, owner, `{"name":"Amex","type":"credit_card"}`)
	chase := create(t, srv, owner, `{"name":"Chase","type":"checking"}`)

	// Case and surrounding spaces do not make a name different.
	wantError(t, send(t, srv, owner, http.MethodPost, "/accounts", `{"name":" amex ","type":"cash"}`), http.StatusConflict, "conflict")
	wantError(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+chase.ID.String(), `{"name":"AMEX"}`), http.StatusConflict, "conflict")
	// Renaming an account to its own name in another case is fine.
	wantAccount(t, send(t, srv, owner, http.MethodPatch, "/accounts/"+amex.ID.String(), `{"name":"AMEX"}`), http.StatusOK)

	// Once archived, the name is free again.
	wantAccount(t, send(t, srv, owner, http.MethodPost, "/accounts/"+amex.ID.String()+"/archive", ""), http.StatusOK)
	newAmex := create(t, srv, owner, `{"name":"Amex","type":"credit_card"}`)
	if newAmex.ID == amex.ID {
		t.Fatal("got the archived account back, want a new one")
	}

	// Unarchiving into a name now in use is a conflict, and leaves it
	// archived.
	wantError(t, send(t, srv, owner, http.MethodPost, "/accounts/"+amex.ID.String()+"/unarchive", ""), http.StatusConflict, "conflict")
	if got := wantAccount(t, send(t, srv, owner, http.MethodGet, "/accounts/"+amex.ID.String(), ""), http.StatusOK); !got.Archived {
		t.Errorf("after failed unarchive = %+v, want still archived", got)
	}

	// The same name in another household is fine.
	other := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)
	create(t, srv, other, `{"name":"Amex","type":"credit_card"}`)
}

func TestAccountsCrossHousehold(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	a := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)
	b := testutil.LoginAs(t, srv, store.HouseholdRoleOwner)

	aAcct := create(t, srv, a, `{"name":"A Checking","type":"checking","last4":"1111"}`)
	create(t, srv, b, `{"name":"B Checking","type":"checking"}`)
	path := "/accounts/" + aAcct.ID.String()

	for _, tt := range []struct{ method, path, body string }{
		{http.MethodGet, path, ""},
		{http.MethodPatch, path, `{"name":"Stolen","last4":"9999"}`},
		{http.MethodPost, path + "/archive", ""},
		{http.MethodPost, path + "/unarchive", ""},
	} {
		wantError(t, send(t, srv, b, tt.method, tt.path, tt.body), http.StatusNotFound, "not_found")
	}

	for _, q := range []string{"", "?include_archived=true"} {
		for _, acct := range list(t, srv, b, q) {
			if acct.ID == aAcct.ID {
				t.Errorf("B's list%s has A's account", q)
			}
		}
	}

	// A's account is untouched.
	if got := wantAccount(t, send(t, srv, a, http.MethodGet, path, ""), http.StatusOK); !reflect.DeepEqual(got, aAcct) {
		t.Errorf("A's account = %+v, want %+v", got, aAcct)
	}

	// Archived accounts are just as hidden.
	wantAccount(t, send(t, srv, a, http.MethodPost, path+"/archive", ""), http.StatusOK)
	wantError(t, send(t, srv, b, http.MethodGet, path, ""), http.StatusNotFound, "not_found")
	wantError(t, send(t, srv, b, http.MethodPost, path+"/unarchive", ""), http.StatusNotFound, "not_found")
	if got := wantAccount(t, send(t, srv, a, http.MethodGet, path, ""), http.StatusOK); !got.Archived {
		t.Errorf("B unarchived A's account: %+v", got)
	}

	// Unknown and malformed ids are 404 too.
	wantError(t, send(t, srv, a, http.MethodGet, "/accounts/"+uuid.NewString(), ""), http.StatusNotFound, "not_found")
	wantError(t, send(t, srv, a, http.MethodGet, "/accounts/not-a-uuid", ""), http.StatusNotFound, "not_found")
	wantError(t, send(t, srv, a, http.MethodPatch, "/accounts/not-a-uuid", `{"name":"X"}`), http.StatusNotFound, "not_found")
}

func TestAccountsViewer(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	viewer := testutil.LoginAs(t, srv, store.HouseholdRoleViewer)

	// Someone with write access made this account in the viewer's household.
	q := store.New(srv.Pool)
	if err := accounts.SeedDefaults(t.Context(), q, householdOf(t, srv, viewer)); err != nil {
		t.Fatal(err)
	}

	items := list(t, srv, viewer, "")
	if len(items) != 1 || items[0].Name != "Cash" {
		t.Fatalf("viewer list = %+v, want the Cash account", items)
	}
	path := "/accounts/" + items[0].ID.String()
	wantAccount(t, send(t, srv, viewer, http.MethodGet, path, ""), http.StatusOK)

	for _, tt := range []struct{ method, path, body string }{
		{http.MethodPost, "/accounts", `{"name":"Amex","type":"credit_card"}`},
		{http.MethodPatch, path, `{"name":"Renamed"}`},
		{http.MethodPost, path + "/archive", ""},
		{http.MethodPost, path + "/unarchive", ""},
	} {
		wantError(t, send(t, srv, viewer, tt.method, tt.path, tt.body), http.StatusForbidden, "forbidden")
	}

	if got := list(t, srv, viewer, "?include_archived=true"); len(got) != 1 || !reflect.DeepEqual(got[0], items[0]) {
		t.Errorf("after viewer writes list = %+v, want unchanged %+v", got, items)
	}
}

func TestAccountsNeedSession(t *testing.T) {
	t.Parallel()
	srv := testutil.NewTestServer(t)
	id := uuid.NewString()
	for _, tt := range []struct{ method, path, body string }{
		{http.MethodGet, "/accounts", ""},
		{http.MethodPost, "/accounts", `{"name":"Amex","type":"credit_card"}`},
		{http.MethodGet, "/accounts/" + id, ""},
		{http.MethodPatch, "/accounts/" + id, `{"name":"X"}`},
		{http.MethodPost, "/accounts/" + id + "/archive", ""},
		{http.MethodPost, "/accounts/" + id + "/unarchive", ""},
	} {
		wantError(t, send(t, srv, nil, tt.method, tt.path, tt.body), http.StatusUnauthorized, "unauthenticated")
	}
}
