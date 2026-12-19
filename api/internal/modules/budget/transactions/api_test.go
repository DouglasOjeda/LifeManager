package transactions_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/transactions"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func storedAmount(t *testing.T, f fixture, id uuid.UUID) int64 {
	t.Helper()
	var n int64
	if err := f.srv.Pool.QueryRow(t.Context(), "SELECT amount_cents FROM transactions WHERE id = $1", id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateSetsSign(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	paycheck := f.cat(t, "income", "Paycheck")

	exp := f.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-03","amount_cents":4512,"category_id":%q,"account_id":%q,
		"description":"  HEB weekly shop  ","notes":" bought extra "}`, groceries, f.amex))
	if exp.AmountCents != -4512 || exp.DisplayCents != 4512 || exp.IsRefund || exp.Kind != store.CategoryKindExpense {
		t.Errorf("expense = %+v, want amount -4512, display 4512, not a refund, kind expense", exp)
	}
	if got := storedAmount(t, f, exp.ID); got != -4512 {
		t.Errorf("stored expense = %d, want -4512", got)
	}
	if exp.Description != "HEB weekly shop" || exp.Notes != "bought extra" {
		t.Errorf("text = %q / %q, want trimmed", exp.Description, exp.Notes)
	}
	want := transactions.CategoryRef{ID: groceries, Name: "Groceries", ParentID: f.parent(t, "food"), ParentName: "Food"}
	if exp.Category != want {
		t.Errorf("category = %+v, want %+v", exp.Category, want)
	}
	if exp.Account != (transactions.AccountRef{ID: f.amex, Name: "Amex", Type: store.FinancialAccountTypeCreditCard}) {
		t.Errorf("account = %+v", exp.Account)
	}
	if exp.OccurredOn != "2026-12-03" || exp.OriginalCents != nil || exp.DiscountCents != nil || exp.Recurring != nil {
		t.Errorf("expense = %+v", exp)
	}
	if got := f.queryID(t, "SELECT created_by FROM transactions WHERE id = $1", exp.ID); got != f.user {
		t.Errorf("created_by = %s, want %s", got, f.user)
	}

	inc := f.create(t, expense(paycheck, f.cash, "2026-12-01", 420000))
	if inc.AmountCents != 420000 || inc.DisplayCents != 420000 || inc.IsRefund || inc.Kind != store.CategoryKindIncome {
		t.Errorf("income = %+v, want +420000 income", inc)
	}
	if got := storedAmount(t, f, inc.ID); got != 420000 {
		t.Errorf("stored income = %d, want 420000", got)
	}

	ref := f.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-04","amount_cents":1999,"category_id":%q,"account_id":%q,"is_refund":true}`, groceries, f.amex))
	if ref.AmountCents != 1999 || ref.DisplayCents != 1999 || !ref.IsRefund || ref.Kind != store.CategoryKindExpense {
		t.Errorf("refund = %+v, want +1999 refund on an expense", ref)
	}

	// GET returns the same thing, with exactly the documented keys.
	r := f.send(t, http.MethodGet, "/budget/transactions/"+exp.ID.String(), "")
	if got := decode[transactions.Transaction](t, r, http.StatusOK); !reflect.DeepEqual(got, exp) {
		t.Errorf("GET = %+v, want %+v", got, exp)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(r.Body), &raw); err != nil {
		t.Fatal(err)
	}
	wantKeys := "account,amount_cents,category,created_at,description,discount_cents,display_cents,id,is_refund,kind,notes,occurred_on,original_cents,recurring"
	if got := strings.Join(slices.Sorted(maps.Keys(raw)), ","); got != wantKeys {
		t.Errorf("keys = %s, want %s", got, wantKeys)
	}
	if string(raw["recurring"]) != "null" {
		t.Errorf("recurring = %s, want null", raw["recurring"])
	}
}

func TestPatch(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	coffee := f.cat(t, "food", "Coffee")
	otherIncome := f.cat(t, "income", "Other Income")
	tx := f.create(t, expense(groceries, f.cash, "2026-12-03", 2500))
	path := "/budget/transactions/" + tx.ID.String()

	patch := func(body string) transactions.Transaction {
		t.Helper()
		return decode[transactions.Transaction](t, f.send(t, http.MethodPatch, path, body), http.StatusOK)
	}

	// Moving to an income category flips the sign, and back again.
	got := patch(fmt.Sprintf(`{"category_id":%q}`, otherIncome))
	if got.AmountCents != 2500 || got.Kind != store.CategoryKindIncome || got.Category.ParentName != "Income" {
		t.Errorf("after move to income = %+v, want +2500 income", got)
	}
	if storedAmount(t, f, tx.ID) != 2500 {
		t.Error("stored amount did not flip to positive")
	}
	got = patch(fmt.Sprintf(`{"category_id":%q}`, coffee))
	if got.AmountCents != -2500 || got.Kind != store.CategoryKindExpense {
		t.Errorf("after move back = %+v, want -2500 expense", got)
	}

	// Each field can change; missing fields are kept.
	got = patch(fmt.Sprintf(`{"occurred_on":"2026-12-10","amount_cents":3000,"account_id":%q,"description":" Beans ","notes":"n"}`, f.amex))
	if got.OccurredOn != "2026-12-10" || got.AmountCents != -3000 || got.Account.ID != f.amex ||
		got.Description != "Beans" || got.Notes != "n" || got.Category.ID != coffee {
		t.Errorf("after edit = %+v", got)
	}

	// Refund on and off keeps the amount and flips the sign.
	if got = patch(`{"is_refund":true}`); got.AmountCents != 3000 || !got.IsRefund {
		t.Errorf("refund = %+v, want +3000 refund", got)
	}
	if got = patch(`{"is_refund":false}`); got.AmountCents != -3000 || got.IsRefund {
		t.Errorf("not refund = %+v, want -3000", got)
	}

	// An original price is set, then cleared with null.
	if got = patch(`{"original_cents":4000}`); got.OriginalCents == nil || *got.OriginalCents != 4000 || *got.DiscountCents != 1000 {
		t.Errorf("original = %+v, want 4000 with 1000 off", got)
	}
	if got = patch(`{"original_cents":null}`); got.OriginalCents != nil || got.DiscountCents != nil {
		t.Errorf("cleared original = %+v, want nulls", got)
	}

	// An empty PATCH changes nothing.
	if again := patch(`{}`); !reflect.DeepEqual(again, got) {
		t.Errorf("empty PATCH = %+v, want %+v", again, got)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleEditor)
	tx := f.create(t, expense(f.cat(t, "food", "Coffee"), f.cash, "2026-12-03", 500))
	path := "/budget/transactions/" + tx.ID.String()

	if r := f.send(t, http.MethodDelete, path, ""); r.Status != http.StatusNoContent || r.Body != "" {
		t.Fatalf("delete = %d %q, want 204 with no body", r.Status, r.Body)
	}
	wantError(t, f.send(t, http.MethodGet, path, ""), http.StatusNotFound, "not_found")
	wantError(t, f.send(t, http.MethodDelete, path, ""), http.StatusNotFound, "not_found")
	wantError(t, f.send(t, http.MethodPatch, path, `{"notes":"x"}`), http.StatusNotFound, "not_found")
	wantError(t, f.send(t, http.MethodGet, "/budget/transactions/not-a-uuid", ""), http.StatusNotFound, "not_found")
}

func TestCreateValidation(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	paycheck := f.cat(t, "income", "Paycheck")
	food := f.parent(t, "food")

	archivedCat := f.cat(t, "food", "Restaurants")
	if r := f.send(t, http.MethodPost, "/categories/"+archivedCat.String()+"/archive", ""); r.Status != http.StatusOK {
		t.Fatalf("archive category: %d %s", r.Status, r.Body)
	}
	archivedAcct := f.amex
	if r := f.send(t, http.MethodPost, "/accounts/"+archivedAcct.String()+"/archive", ""); r.Status != http.StatusOK {
		t.Fatalf("archive account: %d %s", r.Status, r.Body)
	}

	// body builds a valid expense on Groceries and Cash with extra JSON
	// fields replacing or adding to it.
	body := func(extra string) string {
		base := map[string]any{
			"occurred_on":  "2026-12-03",
			"amount_cents": 1000,
			"category_id":  groceries.String(),
			"account_id":   f.cash.String(),
		}
		var over map[string]any
		if err := json.Unmarshal([]byte(extra), &over); err != nil {
			t.Fatalf("bad test JSON %s: %v", extra, err)
		}
		maps.Copy(base, over)
		for k, v := range base {
			if v == nil && k != "original_cents" {
				delete(base, k)
			}
		}
		b, err := json.Marshal(base)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	tests := []struct {
		name   string
		extra  string
		fields []string
	}{
		{"missing date", `{"occurred_on":null}`, []string{"occurred_on"}},
		{"bad date", `{"occurred_on":"12/03/2026"}`, []string{"occurred_on"}},
		{"impossible date", `{"occurred_on":"2026-02-30"}`, []string{"occurred_on"}},
		{"more than a year ahead", `{"occurred_on":"2027-12-16"}`, []string{"occurred_on"}},
		{"more than ten years back", `{"occurred_on":"2016-12-14"}`, []string{"occurred_on"}},
		{"missing amount", `{"amount_cents":null}`, []string{"amount_cents"}},
		{"zero amount", `{"amount_cents":0}`, []string{"amount_cents"}},
		{"negative amount", `{"amount_cents":-500}`, []string{"amount_cents"}},
		{"amount over $1M", `{"amount_cents":100000001}`, []string{"amount_cents"}},
		{"missing category", `{"category_id":null}`, []string{"category_id"}},
		{"malformed category", `{"category_id":"groceries"}`, []string{"category_id"}},
		{"unknown category", `{"category_id":"` + uuid.NewString() + `"}`, []string{"category_id"}},
		{"parent category", `{"category_id":"` + food.String() + `"}`, []string{"category_id"}},
		{"archived category", `{"category_id":"` + archivedCat.String() + `"}`, []string{"category_id"}},
		{"missing account", `{"account_id":null}`, []string{"account_id"}},
		{"malformed account", `{"account_id":"cash"}`, []string{"account_id"}},
		{"unknown account", `{"account_id":"` + uuid.NewString() + `"}`, []string{"account_id"}},
		{"archived account", `{"account_id":"` + archivedAcct.String() + `"}`, []string{"account_id"}},
		{"description too long", `{"description":"` + strings.Repeat("é", 121) + `"}`, []string{"description"}},
		{"notes too long", `{"notes":"` + strings.Repeat("n", 1001) + `"}`, []string{"notes"}},
		{"refund on income", `{"category_id":"` + paycheck.String() + `","is_refund":true}`, []string{"is_refund"}},
		{"original on income", `{"category_id":"` + paycheck.String() + `","original_cents":2000}`, []string{"original_cents"}},
		{"original on refund", `{"is_refund":true,"original_cents":2000}`, []string{"original_cents"}},
		{"original equal to amount", `{"original_cents":1000}`, []string{"original_cents"}},
		{"original below amount", `{"original_cents":999}`, []string{"original_cents"}},
		{"original zero", `{"original_cents":0}`, []string{"original_cents"}},
		{"original over $1M", `{"original_cents":100000001}`, []string{"original_cents"}},
		{"several at once", `{"amount_cents":0,"account_id":null,"description":"` + strings.Repeat("d", 121) + `"}`, []string{"amount_cents", "account_id", "description"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wantFields(t, f.send(t, http.MethodPost, "/budget/transactions", body(tt.extra)), tt.fields...)
		})
	}

	// The edges of each bound are allowed.
	for _, extra := range []string{
		`{"occurred_on":"2027-12-15"}`,
		`{"occurred_on":"2016-12-15"}`,
		`{"amount_cents":100000000}`,
		`{"amount_cents":1}`,
		`{"description":"` + strings.Repeat("é", 120) + `","notes":"` + strings.Repeat("n", 1000) + `"}`,
		`{"original_cents":1001}`,
		`{"original_cents":null}`,
	} {
		if r := f.send(t, http.MethodPost, "/budget/transactions", body(extra)); r.Status != http.StatusCreated {
			t.Errorf("%s: status = %d, want 201: %s", extra, r.Status, r.Body)
		}
	}

	// A fractional amount and an unknown field are refused by the decoder.
	wantFields(t, f.send(t, http.MethodPost, "/budget/transactions", body(`{"amount_cents":12.5}`)), "amount_cents")
	wantFields(t, f.send(t, http.MethodPost, "/budget/transactions", body(`{"household_id":"`+uuid.NewString()+`"}`)), "household_id")
}

func TestPatchValidation(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	coffee := f.cat(t, "food", "Coffee")
	paycheck := f.cat(t, "income", "Paycheck")

	// An entry from long ago whose subcategory and account were archived
	// later can still be edited, as long as they stay the same.
	old := insert(t, srv.Pool, f.household, groceries, f.amex, "2015-06-01", -1000)
	oldPath := "/budget/transactions/" + old.String()
	for _, p := range []string{"/categories/" + groceries.String() + "/archive", "/accounts/" + f.amex.String() + "/archive"} {
		if r := f.send(t, http.MethodPost, p, ""); r.Status != http.StatusOK {
			t.Fatalf("%s: %d %s", p, r.Status, r.Body)
		}
	}
	got := decode[transactions.Transaction](t, f.send(t, http.MethodPatch, oldPath,
		fmt.Sprintf(`{"notes":"still fine","category_id":%q,"account_id":%q}`, groceries, f.amex)), http.StatusOK)
	if got.Notes != "still fine" || got.OccurredOn != "2015-06-01" {
		t.Errorf("edit of an old archived entry = %+v", got)
	}
	// Sending its date again checks the range.
	wantFields(t, f.send(t, http.MethodPatch, oldPath, `{"occurred_on":"2015-06-01"}`), "occurred_on")

	tx := f.create(t, expense(coffee, f.cash, "2026-12-03", 1000))
	path := "/budget/transactions/" + tx.ID.String()
	tests := []struct {
		name   string
		body   string
		fields []string
	}{
		{"to an archived category", fmt.Sprintf(`{"category_id":%q}`, groceries), []string{"category_id"}},
		{"to an archived account", fmt.Sprintf(`{"account_id":%q}`, f.amex), []string{"account_id"}},
		{"to a parent", fmt.Sprintf(`{"category_id":%q}`, f.parent(t, "food")), []string{"category_id"}},
		{"empty category", `{"category_id":""}`, []string{"category_id"}},
		{"null category", `{"category_id":null}`, []string{"category_id"}},
		{"null amount", `{"amount_cents":null}`, []string{"amount_cents"}},
		{"null date", `{"occurred_on":null}`, []string{"occurred_on"}},
		{"null description", `{"description":null}`, []string{"description"}},
		{"null notes", `{"notes":null}`, []string{"notes"}},
		{"null refund", `{"is_refund":null}`, []string{"is_refund"}},
		{"zero amount", `{"amount_cents":0}`, []string{"amount_cents"}},
		{"date too far ahead", `{"occurred_on":"2028-01-01"}`, []string{"occurred_on"}},
		{"refund on income", fmt.Sprintf(`{"category_id":%q,"is_refund":true}`, paycheck), []string{"is_refund"}},
		{"original not above amount", `{"original_cents":1000}`, []string{"original_cents"}},
		{"original on income", fmt.Sprintf(`{"category_id":%q,"original_cents":2000}`, paycheck), []string{"original_cents"}},
		{"original on refund", `{"is_refund":true,"original_cents":2000}`, []string{"original_cents"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantFields(t, f.send(t, http.MethodPatch, path, tt.body), tt.fields...)
		})
	}

	// The checks look at the result, not only the fields sent: a discounted
	// expense cannot be moved to income, made a refund or raised to its
	// original price without clearing the original price.
	disc := f.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-03","amount_cents":800,"category_id":%q,"account_id":%q,"original_cents":1000}`, coffee, f.cash))
	discPath := "/budget/transactions/" + disc.ID.String()
	wantFields(t, f.send(t, http.MethodPatch, discPath, fmt.Sprintf(`{"category_id":%q}`, paycheck)), "original_cents")
	wantFields(t, f.send(t, http.MethodPatch, discPath, `{"is_refund":true}`), "original_cents")
	wantFields(t, f.send(t, http.MethodPatch, discPath, `{"amount_cents":1000}`), "original_cents")
	got = decode[transactions.Transaction](t, f.send(t, http.MethodPatch, discPath,
		fmt.Sprintf(`{"category_id":%q,"original_cents":null}`, paycheck)), http.StatusOK)
	if got.AmountCents != 800 || got.OriginalCents != nil {
		t.Errorf("move to income with original cleared = %+v", got)
	}

	// A refund cannot move to income until it stops being a refund.
	ref := f.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-03","amount_cents":800,"category_id":%q,"account_id":%q,"is_refund":true}`, coffee, f.cash))
	refPath := "/budget/transactions/" + ref.ID.String()
	wantFields(t, f.send(t, http.MethodPatch, refPath, fmt.Sprintf(`{"category_id":%q}`, paycheck)), "is_refund")
	got = decode[transactions.Transaction](t, f.send(t, http.MethodPatch, refPath,
		fmt.Sprintf(`{"category_id":%q,"is_refund":false}`, paycheck)), http.StatusOK)
	if got.AmountCents != 800 || got.IsRefund || got.Kind != store.CategoryKindIncome {
		t.Errorf("refund moved to income = %+v", got)
	}

	// Nothing above changed the plain entry.
	if after := decode[transactions.Transaction](t, f.send(t, http.MethodGet, path, ""), http.StatusOK); !reflect.DeepEqual(after, tx) {
		t.Errorf("entry changed by failed PATCHes: %+v, want %+v", after, tx)
	}
}

// 120 rows on a few dates, many sharing a created_at too, so the order
// falls through to the id. Paging through them returns each row exactly
// once, in order.
func TestPagination(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	coffee := f.cat(t, "food", "Coffee")

	stamps := []time.Time{
		time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC),
	}
	type row struct {
		id      uuid.UUID
		on      string
		created time.Time
	}
	var rows []row
	for i := range 120 {
		r := row{
			on:      fmt.Sprintf("2026-12-%02d", 1+i%4),
			created: stamps[i%2],
		}
		r.id = insert(t, srv.Pool, f.household, coffee, f.cash, r.on, -int64(100+i))
		if _, err := srv.Pool.Exec(t.Context(), "UPDATE transactions SET created_at = $1 WHERE id = $2", r.created, r.id); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b row) int {
		if c := strings.Compare(b.on, a.on); c != 0 {
			return c
		}
		if c := b.created.Compare(a.created); c != 0 {
			return c
		}
		return strings.Compare(b.id.String(), a.id.String())
	})
	want := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		want[i] = r.id
	}

	var got []uuid.UUID
	query := "?limit=50"
	pages := 0
	for {
		b := f.list(t, query)
		pages++
		got = append(got, ids(b.Items)...)
		if b.TotalDisplayCents != 120*100+(119*120)/2 {
			t.Errorf("page %d total = %d, want the whole filter's total", pages, b.TotalDisplayCents)
		}
		if b.NextCursor == nil {
			break
		}
		if pages > 5 {
			t.Fatal("too many pages")
		}
		query = "?limit=50&cursor=" + *b.NextCursor
	}
	if pages != 3 {
		t.Errorf("pages = %d, want 3 (50, 50, 20)", pages)
	}
	if !slices.Equal(got, want) {
		t.Errorf("paged order differs from the expected order\n got %v\nwant %v", got, want)
	}

	// Exactly a page worth of rows has no next cursor.
	if b := f.list(t, "?limit=200"); len(b.Items) != 120 || b.NextCursor != nil {
		t.Errorf("limit 200: %d items, cursor %v; want 120 and none", len(b.Items), b.NextCursor)
	}
	if b := f.list(t, "?limit=120"); len(b.Items) != 120 || b.NextCursor != nil {
		t.Errorf("limit 120: %d items, cursor %v; want 120 and none", len(b.Items), b.NextCursor)
	}
	// The default page is 50.
	if b := f.list(t, ""); len(b.Items) != 50 || b.NextCursor == nil {
		t.Errorf("default: %d items, want 50 and a cursor", len(b.Items))
	}
}

func TestListQueryValidation(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	tests := []struct {
		query string
		field string
	}{
		{"?month=2026-13", "month"},
		{"?month=2026-12&from=2026-12-01", "month"},
		{"?from=yesterday", "from"},
		{"?to=2026-12-32", "to"},
		{"?from=2026-12-10&to=2026-12-01", "from"},
		{"?category_id=nope", "category_id"},
		{"?parent_id=nope", "parent_id"},
		{"?account_id=nope", "account_id"},
		{"?kind=transfer", "kind"},
		{"?discounted=maybe", "discounted"},
		{"?limit=0", "limit"},
		{"?limit=201", "limit"},
		{"?limit=ten", "limit"},
		{"?cursor=garbage", "cursor"},
		{"?cursor=" + transactions.Cursor{}.Encode(), "cursor"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()
			wantFields(t, f.send(t, http.MethodGet, "/budget/transactions"+tt.query, ""), tt.field)
		})
	}
}

func TestListFilters(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	coffee := f.cat(t, "food", "Coffee")
	gas := f.cat(t, "transportation", "Gas")
	paycheck := f.cat(t, "income", "Paycheck")

	novEnd := insert(t, srv.Pool, f.household, groceries, f.cash, "2026-11-30", -1000)
	decFirst := insert(t, srv.Pool, f.household, groceries, f.cash, "2026-12-01", -2000)
	decCoffee := insert(t, srv.Pool, f.household, coffee, f.amex, "2026-12-10", -300)
	decRefund := insert(t, srv.Pool, f.household, groceries, f.amex, "2026-12-15", 500)
	decGas := insert(t, srv.Pool, f.household, gas, f.amex, "2026-12-20", -4000)
	decPay := insert(t, srv.Pool, f.household, paycheck, f.cash, "2026-12-31", 420000)
	janFirst := insert(t, srv.Pool, f.household, groceries, f.cash, "2027-01-01", -7000)

	set := func(query string) []uuid.UUID {
		t.Helper()
		got := ids(f.list(t, query).Items)
		slices.SortFunc(got, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return got
	}
	sorted := func(in ...uuid.UUID) []uuid.UUID {
		slices.SortFunc(in, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		return in
	}
	tests := []struct {
		query string
		want  []uuid.UUID
		total int64
	}{
		// Month includes its first and last day, not the days around it.
		{"?month=2026-12", sorted(decFirst, decCoffee, decRefund, decGas, decPay), 2000 + 300 - 500 + 4000 + 420000},
		{"?from=2026-11-30&to=2026-12-01", sorted(novEnd, decFirst), 3000},
		{"?from=2026-12-31", sorted(decPay, janFirst), 420000 + 7000},
		{"?to=2026-11-30", sorted(novEnd), 1000},
		{"?month=2026-12&kind=expense", sorted(decFirst, decCoffee, decRefund, decGas), 2000 + 300 - 500 + 4000},
		{"?month=2026-12&kind=income", sorted(decPay), 420000},
		// The refund takes away from Groceries' total.
		{"?month=2026-12&category_id=" + groceries.String(), sorted(decFirst, decRefund), 2000 - 500},
		{"?month=2026-12&parent_id=" + f.parent(t, "food").String(), sorted(decFirst, decCoffee, decRefund), 2000 + 300 - 500},
		{"?account_id=" + f.amex.String(), sorted(decCoffee, decRefund, decGas), 300 - 500 + 4000},
		{"?month=2027-01", sorted(janFirst), 7000},
		{"?month=2026-10", []uuid.UUID{}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			t.Parallel()
			if got := set(tt.query); !slices.Equal(got, tt.want) {
				t.Errorf("ids = %v, want %v", got, tt.want)
			}
			if got := f.list(t, tt.query).TotalDisplayCents; got != tt.total {
				t.Errorf("total_display_cents = %d, want %d", got, tt.total)
			}
		})
	}
}

func TestDiscount(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	f := newFixture(t, srv, store.HouseholdRoleOwner)
	groceries := f.cat(t, "food", "Groceries")
	clothing := f.cat(t, "personal", "Clothing")

	a := f.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-03","amount_cents":4512,"category_id":%q,"account_id":%q,"original_cents":5200}`, groceries, f.cash))
	if a.OriginalCents == nil || *a.OriginalCents != 5200 || a.DiscountCents == nil || *a.DiscountCents != 688 || a.DisplayCents != 4512 {
		t.Fatalf("discounted = %+v, want original 5200, discount 688, paid 4512", a)
	}
	var stored pgtype.Int8
	if err := srv.Pool.QueryRow(t.Context(), "SELECT original_cents FROM transactions WHERE id = $1", a.ID).Scan(&stored); err != nil || stored.Int64 != 5200 {
		t.Fatalf("stored original = %+v (%v), want 5200", stored, err)
	}
	b := f.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-05","amount_cents":3000,"category_id":%q,"account_id":%q,"original_cents":5000}`, clothing, f.cash))
	f.create(t, expense(groceries, f.cash, "2026-12-06", 1000))
	// Last month's discount is outside the month filter.
	f.create(t, fmt.Sprintf(`{"occurred_on":"2026-11-28","amount_cents":100,"category_id":%q,"account_id":%q,"original_cents":900}`, groceries, f.cash))

	all := f.list(t, "?month=2026-12")
	if len(all.Items) != 3 || all.TotalDiscountCents != 688+2000 || all.TotalDisplayCents != 4512+3000+1000 {
		t.Errorf("month: %d items, discount %d, total %d", len(all.Items), all.TotalDiscountCents, all.TotalDisplayCents)
	}
	disc := f.list(t, "?month=2026-12&discounted=true")
	if got := ids(disc.Items); !slices.Equal(got, []uuid.UUID{b.ID, a.ID}) {
		t.Errorf("discounted = %v, want [%s %s]", got, b.ID, a.ID)
	}
	if disc.TotalDiscountCents != 2688 || disc.TotalDisplayCents != 7512 {
		t.Errorf("discounted totals = %d / %d, want 2688 / 7512", disc.TotalDiscountCents, disc.TotalDisplayCents)
	}
	if got := f.list(t, "?month=2026-12&discounted=false"); len(got.Items) != 3 {
		t.Errorf("discounted=false: %d items, want all 3", len(got.Items))
	}
}

func TestEntryHints(t *testing.T) {
	t.Parallel()
	srv := newServer(t)

	type hints struct {
		TopCategories         []uuid.UUID             `json:"top_categories"`
		LastAccountByCategory map[uuid.UUID]uuid.UUID `json:"last_account_by_category"`
		LastAccountID         *uuid.UUID              `json:"last_account_id"`
	}
	get := func(f fixture, query string) hints {
		t.Helper()
		return decode[hints](t, f.send(t, http.MethodGet, "/budget/transactions/entry-hints"+query, ""), http.StatusOK)
	}

	t.Run("new household falls back", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, srv, store.HouseholdRoleOwner)
		h := get(f, "")
		want := []uuid.UUID{f.cat(t, "food", "Groceries"), f.cat(t, "transportation", "Gas"), f.cat(t, "personal", "Clothing")}
		if !slices.Equal(h.TopCategories, want) {
			t.Errorf("top = %v, want Groceries, Gas, Clothing %v", h.TopCategories, want)
		}
		if len(h.LastAccountByCategory) != 0 || h.LastAccountID != nil {
			t.Errorf("accounts = %v / %v, want empty and null", h.LastAccountByCategory, h.LastAccountID)
		}
		r := f.send(t, http.MethodGet, "/budget/transactions/entry-hints", "")
		if !strings.Contains(r.Body, `"last_account_by_category":{}`) || !strings.Contains(r.Body, `"last_account_id":null`) {
			t.Errorf("body = %s, want an empty object and null", r.Body)
		}
		inc := get(f, "?kind=income")
		if !slices.Equal(inc.TopCategories, []uuid.UUID{f.cat(t, "income", "Paycheck")}) {
			t.Errorf("income top = %v, want Paycheck", inc.TopCategories)
		}

		// Fallbacks skip archived subcategories and renamed parents still
		// work, since they are found by slug.
		groceries := f.cat(t, "food", "Groceries")
		f.send(t, http.MethodPost, "/categories/"+groceries.String()+"/archive", "")
		f.send(t, http.MethodPatch, "/categories/"+f.parent(t, "food").String(), `{"name":"Eating"}`)
		h = get(f, "")
		if len(h.TopCategories) != 3 || h.TopCategories[0] != f.cat(t, "food", "Restaurants") {
			t.Errorf("top after archiving Groceries = %v, want Restaurants first", h.TopCategories)
		}
	})

	t.Run("ranks by use in the last 60 days", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, srv, store.HouseholdRoleOwner)
		q := func(slug, name string) uuid.UUID { return f.cat(t, slug, name) }
		coffee, restaurants, gas, haircut := q("food", "Coffee"), q("food", "Restaurants"), q("transportation", "Gas"), q("personal", "Haircut")
		hobbies, travel, gifts, electric := q("entertainment", "Hobbies"), q("entertainment", "Travel"), q("giving", "Gifts"), q("utilities", "Electric")
		pay := q("income", "Paycheck")

		add := func(cat uuid.UUID, n int, date string) {
			for range n {
				insert(t, srv.Pool, f.household, cat, f.cash, date, -100)
			}
		}
		add(coffee, 5, "2026-12-14")
		add(restaurants, 4, "2026-11-01")
		add(gas, 3, "2026-10-17") // the 60th day back, today included: counts
		add(haircut, 2, "2026-12-15")
		add(hobbies, 1, "2026-12-01")
		add(electric, 9, "2026-10-16") // 61 days back: too old
		add(travel, 1, "2026-12-20")   // in the future: not counted
		add(gifts, 7, "2026-12-02")    // archived below: excluded
		add(pay, 8, "2026-12-01")      // income: not an expense chip
		f.send(t, http.MethodPost, "/categories/"+gifts.String()+"/archive", "")

		h := get(f, "?kind=expense")
		// Five from history, then the first fallback not already there
		// (Groceries), up to six.
		want := []uuid.UUID{coffee, restaurants, gas, haircut, hobbies, q("food", "Groceries")}
		if !slices.Equal(h.TopCategories, want) {
			t.Errorf("top = %v\nwant %v", h.TopCategories, want)
		}

		// Six or more used: no fallback, capped at six.
		add(q("health", "Pharmacy"), 1, "2026-12-03")
		add(q("health", "Fitness"), 1, "2026-12-03")
		h = get(f, "")
		if len(h.TopCategories) != 6 || slices.Contains(h.TopCategories, q("food", "Groceries")) {
			t.Errorf("top = %v, want six from history", h.TopCategories)
		}
	})

	t.Run("last account per category", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, srv, store.HouseholdRoleOwner)
		groceries, coffee, gas := f.cat(t, "food", "Groceries"), f.cat(t, "food", "Coffee"), f.cat(t, "transportation", "Gas")
		pay := f.cat(t, "income", "Paycheck")
		visa := f.queryID(t, "INSERT INTO financial_accounts (household_id, name, type) VALUES ($1, 'Visa', 'credit_card') RETURNING id", f.household)
		checking := f.queryID(t, "INSERT INTO financial_accounts (household_id, name, type) VALUES ($1, 'Checking', 'checking') RETURNING id", f.household)

		insert(t, srv.Pool, f.household, groceries, f.cash, "2026-12-01", -100)
		insert(t, srv.Pool, f.household, groceries, f.amex, "2026-12-10", -100)
		insert(t, srv.Pool, f.household, groceries, f.cash, "2026-12-05", -100) // entered later, but older
		insert(t, srv.Pool, f.household, coffee, visa, "2026-12-12", -100)
		insert(t, srv.Pool, f.household, coffee, f.cash, "2026-12-11", -100)
		insert(t, srv.Pool, f.household, gas, f.cash, "2025-01-01", -100) // older than 60 days still counts
		insert(t, srv.Pool, f.household, pay, checking, "2026-12-14", 1000)

		h := get(f, "")
		want := map[uuid.UUID]uuid.UUID{groceries: f.amex, coffee: visa, gas: f.cash}
		if !maps.Equal(h.LastAccountByCategory, want) {
			t.Errorf("by category = %v, want %v", h.LastAccountByCategory, want)
		}
		if h.LastAccountID == nil || *h.LastAccountID != visa {
			t.Errorf("last account = %v, want Visa %s", h.LastAccountID, visa)
		}
		inc := get(f, "?kind=income")
		if inc.LastAccountID == nil || *inc.LastAccountID != checking || !maps.Equal(inc.LastAccountByCategory, map[uuid.UUID]uuid.UUID{pay: checking}) {
			t.Errorf("income hints = %+v, want Checking", inc)
		}

		// An archived account is never suggested: the next latest active
		// one is.
		f.send(t, http.MethodPost, "/accounts/"+visa.String()+"/archive", "")
		h = get(f, "")
		if h.LastAccountByCategory[coffee] != f.cash || h.LastAccountID == nil || *h.LastAccountID != f.cash {
			t.Errorf("after archiving Visa = %+v, want Cash for Coffee and overall (Coffee, Dec 11)", h)
		}
	})

	t.Run("bad kind", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t, srv, store.HouseholdRoleViewer)
		wantFields(t, f.send(t, http.MethodGet, "/budget/transactions/entry-hints?kind=transfer", ""), "kind")
	})
}

func TestCrossHousehold(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	a := newFixture(t, srv, store.HouseholdRoleOwner)
	b := newFixture(t, srv, store.HouseholdRoleOwner)
	aGroceries := a.cat(t, "food", "Groceries")
	bGroceries := b.cat(t, "food", "Groceries")

	aTx := a.create(t, fmt.Sprintf(`{"occurred_on":"2026-12-03","amount_cents":1000,"category_id":%q,"account_id":%q,"original_cents":1500}`, aGroceries, a.amex))
	aPath := "/budget/transactions/" + aTx.ID.String()

	// B cannot see, change or delete A's entry: 404, as if it did not exist.
	wantError(t, b.send(t, http.MethodGet, aPath, ""), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodPatch, aPath, `{"notes":"mine now"}`), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodDelete, aPath, ""), http.StatusNotFound, "not_found")

	// B's list, totals and hints show none of A's data, even when filtering
	// by A's ids.
	for _, q := range []string{"", "?month=2026-12", "?category_id=" + aGroceries.String(), "?account_id=" + a.amex.String(),
		"?parent_id=" + a.parent(t, "food").String(), "?discounted=true"} {
		l := b.list(t, q)
		if len(l.Items) != 0 || l.TotalDisplayCents != 0 || l.TotalDiscountCents != 0 {
			t.Errorf("B list %q = %+v, want empty", q, l)
		}
	}
	r := b.send(t, http.MethodGet, "/budget/transactions/entry-hints", "")
	if r.Status != http.StatusOK || strings.Contains(r.Body, aGroceries.String()) || strings.Contains(r.Body, a.amex.String()) {
		t.Errorf("B hints = %d %s, want none of A's ids", r.Status, r.Body)
	}

	// B cannot use A's category or account, on create or edit: a 400 on
	// the field.
	wantFields(t, b.send(t, http.MethodPost, "/budget/transactions", expense(aGroceries, b.cash, "2026-12-03", 100)), "category_id")
	wantFields(t, b.send(t, http.MethodPost, "/budget/transactions", expense(bGroceries, a.cash, "2026-12-03", 100)), "account_id")
	bTx := b.create(t, expense(bGroceries, b.cash, "2026-12-03", 100))
	bPath := "/budget/transactions/" + bTx.ID.String()
	wantFields(t, b.send(t, http.MethodPatch, bPath, fmt.Sprintf(`{"category_id":%q}`, aGroceries)), "category_id")
	wantFields(t, b.send(t, http.MethodPatch, bPath, fmt.Sprintf(`{"account_id":%q}`, a.amex)), "account_id")

	// A's entry is untouched.
	if got := decode[transactions.Transaction](t, a.send(t, http.MethodGet, aPath, ""), http.StatusOK); !reflect.DeepEqual(got, aTx) {
		t.Errorf("A's entry = %+v, want %+v", got, aTx)
	}
	if l := a.list(t, ""); len(l.Items) != 1 {
		t.Errorf("A's list has %d items, want 1", len(l.Items))
	}
}

// The database itself refuses an entry that points at another household's
// category or account, even if a service check were missed.
func TestForeignKeysStayInHousehold(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	a := newFixture(t, srv, store.HouseholdRoleOwner)
	b := newFixture(t, srv, store.HouseholdRoleOwner)
	d := pgtype.Date{Time: time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), Valid: true}
	for name, arg := range map[string]store.CreateTransactionParams{
		"category": {HouseholdID: b.household, OccurredOn: d, AmountCents: -1, CategoryID: a.cat(t, "food", "Coffee"), AccountID: b.cash},
		"account":  {HouseholdID: b.household, OccurredOn: d, AmountCents: -1, CategoryID: b.cat(t, "food", "Coffee"), AccountID: a.cash},
	} {
		_, err := store.New(srv.Pool).CreateTransaction(t.Context(), arg)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
			t.Errorf("%s from another household: err = %v, want a foreign key violation", name, err)
		}
	}
}

func TestViewerCannotWrite(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	v := newFixture(t, srv, store.HouseholdRoleViewer)
	coffee := v.cat(t, "food", "Coffee")
	id := insert(t, srv.Pool, v.household, coffee, v.cash, "2026-12-03", -500)
	path := "/budget/transactions/" + id.String()

	wantError(t, v.send(t, http.MethodPost, "/budget/transactions", expense(coffee, v.cash, "2026-12-03", 100)), http.StatusForbidden, "forbidden")
	wantError(t, v.send(t, http.MethodPatch, path, `{"notes":"x"}`), http.StatusForbidden, "forbidden")
	wantError(t, v.send(t, http.MethodDelete, path, ""), http.StatusForbidden, "forbidden")

	// Reads work.
	if got := decode[transactions.Transaction](t, v.send(t, http.MethodGet, path, ""), http.StatusOK); got.AmountCents != -500 {
		t.Errorf("viewer GET = %+v", got)
	}
	if l := v.list(t, ""); len(l.Items) != 1 {
		t.Errorf("viewer list has %d items, want 1", len(l.Items))
	}
	if r := v.send(t, http.MethodGet, "/budget/transactions/entry-hints", ""); r.Status != http.StatusOK {
		t.Errorf("viewer hints = %d", r.Status)
	}
	if storedAmount(t, v, id) != -500 {
		t.Error("viewer changed the entry")
	}
}

func TestNeedsSession(t *testing.T) {
	t.Parallel()
	srv := newServer(t)
	id := uuid.NewString()
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/budget/transactions"},
		{http.MethodGet, "/budget/transactions/entry-hints"},
		{http.MethodGet, "/budget/transactions/" + id},
		{http.MethodPost, "/budget/transactions"},
		{http.MethodPatch, "/budget/transactions/" + id},
		{http.MethodDelete, "/budget/transactions/" + id},
	} {
		wantError(t, send(t, srv, nil, c.method, c.path, ""), http.StatusUnauthorized, "unauthenticated")
	}
}
