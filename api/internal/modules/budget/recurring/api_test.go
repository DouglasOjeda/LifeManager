package recurring_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/recurring"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/transactions"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

func date(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

// An auto rule adds a confirmed occurrence and its entry for each date due
// through today, right when it is created. Generating again adds nothing.
func TestAutoRule(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rent := f.cat(t, "housing", "Rent/Mortgage")

	rule := f.createRule(t, ruleBody("  Rent  ", 150000, rent, f.amex, 1, "auto", "2026-10-01", ""))
	if rule.Name != "Rent" || rule.AmountCents != 150000 || rule.Kind != store.CategoryKindExpense ||
		rule.Category.ID != rent || rule.Category.ParentName != "Housing" || rule.Account.ID != f.amex ||
		rule.Cadence != store.RecurringCadenceMonthly || rule.DayOfMonth != 1 || rule.MonthOfYear != nil ||
		rule.Mode != store.RecurringModeAuto || rule.StartsOn != "2026-10-01" || rule.EndsOn != nil || rule.Paused {
		t.Errorf("created rule = %+v", rule)
	}
	if rule.NextDueOn == nil || *rule.NextDueOn != "2027-01-01" {
		t.Errorf("next_due_on = %v, want 2027-01-01", rule.NextDueOn)
	}

	occ := f.occurrences(t, rule.ID)
	if got := summary(occ); got != "2026-10-01 confirmed, 2026-11-01 confirmed, 2026-12-01 confirmed" {
		t.Fatalf("occurrences = %s", got)
	}
	for _, o := range occ {
		if !o.TransactionID.Valid {
			t.Fatalf("occurrence %s has no transaction", o.DueOn)
		}
		got := decode[transactions.Transaction](t, f.send(t, http.MethodGet, "/budget/transactions/"+o.TransactionID.UUID.String(), ""), http.StatusOK)
		if got.OccurredOn != o.DueOn || got.AmountCents != -150000 || got.Description != "Rent" ||
			got.Category.ID != rent || got.Account.ID != f.amex {
			t.Errorf("transaction for %s = %+v", o.DueOn, got)
		}
		// The detail names the rule it came from.
		if got.Recurring == nil || got.Recurring.RuleID != rule.ID || got.Recurring.Name != "Rent" {
			t.Errorf("transaction for %s recurring = %+v, want the rule", o.DueOn, got.Recurring)
		}
	}
	// The app added them, not a user.
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1 AND created_by IS NULL", f.household); n != 3 {
		t.Errorf("%d transactions with no created_by, want 3", n)
	}

	// The list shows the rule too.
	list := decode[struct {
		Items []transactions.Transaction `json:"items"`
	}](t, f.send(t, http.MethodGet, "/budget/transactions?month=2026-12", ""), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].Recurring == nil || list.Items[0].Recurring.Name != "Rent" {
		t.Errorf("list = %+v, want December's rent with its rule", list.Items)
	}

	// Generating again, from the job or the month screen, adds nothing.
	n, err := e.svc.GenerateDue(t.Context(), f.household, date("2026-12-15"))
	if err != nil || n != 0 {
		t.Errorf("GenerateDue again = %d, %v, want 0", n, err)
	}
	f.pendingCount(t, "2026-12")
	if got := summary(f.occurrences(t, rule.ID)); got != "2026-10-01 confirmed, 2026-11-01 confirmed, 2026-12-01 confirmed" {
		t.Errorf("occurrences after generating again = %s", got)
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); n != 3 {
		t.Errorf("%d transactions, want 3", n)
	}
	// Nothing waits for a confirm.
	if p := f.pending(t); len(p) != 0 {
		t.Errorf("pending = %+v, want none", p)
	}
}

// Income rules add positive entries.
func TestIncomeRule(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rule := f.createRule(t, ruleBody("Paycheck", 420000, f.cat(t, "income", "Paycheck"), f.cash, 15, "auto", "2026-12-01", ""))
	if rule.Kind != store.CategoryKindIncome {
		t.Errorf("kind = %s, want income", rule.Kind)
	}
	occ := f.occurrences(t, rule.ID)
	if len(occ) != 1 || occ[0].DueOn != "2026-12-15" {
		t.Fatalf("occurrences = %s, want December 15 (today)", summary(occ))
	}
	got := decode[transactions.Transaction](t, f.send(t, http.MethodGet, "/budget/transactions/"+occ[0].TransactionID.UUID.String(), ""), http.StatusOK)
	if got.AmountCents != 420000 || got.Kind != store.CategoryKindIncome {
		t.Errorf("paycheck = %+v, want +420000 income", got)
	}
}

// A confirm rule only adds pending occurrences. Confirming adds the entry
// (adjusted or as is) and resolves it once; skipping adds nothing.
func TestConfirmAndSkip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	streaming := f.cat(t, "personal", "Subscriptions")

	rule := f.createRule(t, ruleBody("Netflix", 1599, streaming, f.cash, 20, "confirm", "2026-10-01", ""))
	if got := summary(f.occurrences(t, rule.ID)); got != "2026-10-20 pending, 2026-11-20 pending" {
		t.Fatalf("occurrences = %s", got)
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); n != 0 {
		t.Errorf("%d transactions, want none before a confirm", n)
	}
	if *rule.NextDueOn != "2026-12-20" {
		t.Errorf("next_due_on = %s, want 2026-12-20", *rule.NextDueOn)
	}

	pending := f.pending(t)
	if len(pending) != 2 || pending[0].DueOn != "2026-10-20" || pending[1].DueOn != "2026-11-20" {
		t.Fatalf("pending = %+v, want October then November", pending)
	}
	p := pending[0]
	if p.Rule.ID != rule.ID || p.Rule.Name != "Netflix" || p.AmountCents != 1599 || p.Kind != store.CategoryKindExpense ||
		p.Category.ID != streaming || p.Category.ParentName != "Personal" || p.Account.ID != f.cash {
		t.Errorf("pending item = %+v", p)
	}

	// The month screen counts what is due by the end of that month.
	for month, want := range map[string]int64{"2026-09": 0, "2026-10": 1, "2026-11": 2, "2026-12": 2, "2027-01": 2} {
		if got := f.pendingCount(t, month); got != want {
			t.Errorf("%s pending_recurring_count = %d, want %d", month, got, want)
		}
	}

	// A bad adjustment changes nothing: the occurrence stays pending.
	octPath := "/budget/recurring/occurrences/" + p.ID.String()
	wantFields(t, f.send(t, http.MethodPost, octPath+"/confirm", `{"amount_cents":0}`), "amount_cents")
	wantFields(t, f.send(t, http.MethodPost, octPath+"/confirm", `{"occurred_on":"October"}`), "occurred_on")
	wantFields(t, f.send(t, http.MethodPost, octPath+"/confirm", fmt.Sprintf(`{"account_id":%q}`, uuid.New())), "account_id")
	wantFields(t, f.send(t, http.MethodPost, octPath+"/confirm", `{"account_id":"nope"}`), "account_id")
	wantError(t, f.send(t, http.MethodPost, octPath+"/confirm", `{"nope":1}`), http.StatusBadRequest, "validation_failed")
	if got := summary(f.occurrences(t, rule.ID)); got != "2026-10-20 pending, 2026-11-20 pending" {
		t.Fatalf("occurrences after bad confirms = %s", got)
	}

	// Confirm October with every field adjusted.
	tx := decode[transactions.Transaction](t, f.send(t, http.MethodPost, octPath+"/confirm",
		fmt.Sprintf(`{"amount_cents":1799,"occurred_on":"2026-10-21","account_id":%q}`, f.amex)), http.StatusOK)
	if tx.AmountCents != -1799 || tx.OccurredOn != "2026-10-21" || tx.Account.ID != f.amex || tx.Description != "Netflix" ||
		tx.Category.ID != streaming || tx.Recurring == nil || tx.Recurring.RuleID != rule.ID {
		t.Errorf("confirmed transaction = %+v", tx)
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE id = $1 AND created_by = $2", tx.ID, f.user); n != 1 {
		t.Error("confirmed transaction is not created_by the user who confirmed it")
	}
	occ := f.occurrences(t, rule.ID)
	if occ[0].Status != "confirmed" || occ[0].TransactionID.UUID != tx.ID {
		t.Errorf("October = %+v, want confirmed with the transaction", occ[0])
	}
	// The rule itself is unchanged.
	if r := f.rules(t)[0]; r.AmountCents != 1599 || r.Account.ID != f.cash {
		t.Errorf("rule after an adjusted confirm = %+v", r)
	}

	// Twice is a conflict, and adds nothing.
	wantError(t, f.send(t, http.MethodPost, octPath+"/confirm", ""), http.StatusConflict, "conflict")
	wantError(t, f.send(t, http.MethodPost, octPath+"/skip", ""), http.StatusConflict, "conflict")

	// Skip November: nothing is added. Then it cannot be confirmed.
	novPath := "/budget/recurring/occurrences/" + pending[1].ID.String()
	if r := f.send(t, http.MethodPost, novPath+"/skip", ""); r.Status != http.StatusNoContent {
		t.Fatalf("skip = %d %s", r.Status, r.Body)
	}
	wantError(t, f.send(t, http.MethodPost, novPath+"/skip", ""), http.StatusConflict, "conflict")
	wantError(t, f.send(t, http.MethodPost, novPath+"/confirm", "{}"), http.StatusConflict, "conflict")
	if got := summary(f.occurrences(t, rule.ID)); got != "2026-10-20 confirmed, 2026-11-20 skipped" {
		t.Errorf("occurrences = %s", got)
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); n != 1 {
		t.Errorf("%d transactions, want 1", n)
	}
	if p := f.pending(t); len(p) != 0 {
		t.Errorf("pending = %+v, want none", p)
	}
	if got := f.pendingCount(t, "2026-12"); got != 0 {
		t.Errorf("pending_recurring_count = %d, want 0", got)
	}

	// December comes due: confirm as is, with no body, takes the rule's
	// values and the due date.
	e.clock.setDate(t, "2026-12-20")
	if got := f.pendingCount(t, "2026-12"); got != 1 {
		t.Fatalf("pending_recurring_count on the 20th = %d, want 1", got)
	}
	decPath := "/budget/recurring/occurrences/" + f.pendingID(t, rule.ID, "2026-12-20").String()
	tx = decode[transactions.Transaction](t, f.send(t, http.MethodPost, decPath+"/confirm", ""), http.StatusOK)
	if tx.AmountCents != -1599 || tx.OccurredOn != "2026-12-20" || tx.Account.ID != f.cash {
		t.Errorf("confirmed as is = %+v", tx)
	}

	// Unknown and malformed ids are 404.
	for _, id := range []string{uuid.NewString(), "nope"} {
		wantError(t, f.send(t, http.MethodPost, "/budget/recurring/occurrences/"+id+"/confirm", ""), http.StatusNotFound, "not_found")
		wantError(t, f.send(t, http.MethodPost, "/budget/recurring/occurrences/"+id+"/skip", ""), http.StatusNotFound, "not_found")
	}
}

// Two confirms of the same occurrence at the same time add one entry.
func TestConfirmConcurrent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rule := f.createRule(t, ruleBody("Gym", 4000, f.cat(t, "health", "Fitness"), f.cash, 1, "confirm", "2026-12-01", ""))
	path := "/budget/recurring/occurrences/" + f.pendingID(t, rule.ID, "2026-12-01").String() + "/confirm"

	const n = 5
	statuses := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { statuses[i] = f.send(t, http.MethodPost, path, "").Status })
	}
	wg.Wait()
	ok := 0
	for _, s := range statuses {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
		default:
			t.Errorf("status %d, want 200 or 409", s)
		}
	}
	if ok != 1 {
		t.Errorf("%d confirms succeeded, want 1 (%v)", ok, statuses)
	}
	if c := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); c != 1 {
		t.Errorf("%d transactions, want 1", c)
	}
}

// Generation running several times at once never doubles anything.
func TestGenerateConcurrent(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	auto := f.insertRule(t, "Rent", 150000, f.cat(t, "housing", "Rent/Mortgage"), 1, "auto", "2026-06-01")
	confirm := f.insertRule(t, "Phone", 6000, f.cat(t, "utilities", "Phone"), 31, "confirm", "2026-06-01")

	const n = 6
	added := make([]int, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			var err error
			added[i], err = e.svc.GenerateDue(context.WithoutCancel(t.Context()), f.household, date("2026-12-15"))
			if err != nil {
				t.Errorf("GenerateDue: %v", err)
			}
		})
	}
	wg.Wait()
	total := 0
	for _, a := range added {
		total += a
	}
	// June to December is 7 for rent; the phone bill on the 31st is due
	// June 30 to November 30, 6.
	if total != 13 {
		t.Errorf("runs added %v, %d in all, want 13", added, total)
	}
	if got := len(f.occurrences(t, auto)); got != 7 {
		t.Errorf("rent has %d occurrences, want 7", got)
	}
	if got := summary(f.occurrences(t, confirm)); got != "2026-06-30 pending, 2026-07-31 pending, 2026-08-31 pending, "+
		"2026-09-30 pending, 2026-10-31 pending, 2026-11-30 pending" {
		t.Errorf("phone = %s", got)
	}
	if c := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); c != 7 {
		t.Errorf("%d transactions, want 7", c)
	}
}

// A rule that starts long ago adds at most MaxCatchUp per run, oldest
// first; the next run carries on.
func TestCatchUpCap(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rule := f.createRule(t, ruleBody("Storage", 5000, f.cat(t, "housing", "Rent/Mortgage"), f.cash, 15, "auto", "2024-10-15", ""))

	// October 2024 to December 2026 is 27 due dates.
	occ := f.occurrences(t, rule.ID)
	if len(occ) != recurring.MaxCatchUp || occ[0].DueOn != "2024-10-15" || occ[23].DueOn != "2026-09-15" {
		t.Fatalf("after create: %d occurrences (%s), want the oldest %d", len(occ), summary(occ), recurring.MaxCatchUp)
	}
	n, err := e.svc.GenerateDue(t.Context(), f.household, date("2026-12-15"))
	if err != nil || n != 3 {
		t.Errorf("second run added %d, %v, want 3", n, err)
	}
	occ = f.occurrences(t, rule.ID)
	if len(occ) != 27 || occ[26].DueOn != "2026-12-15" {
		t.Errorf("after the second run: %d occurrences, last %s", len(occ), occ[len(occ)-1].DueOn)
	}
	if c := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); c != 27 {
		t.Errorf("%d transactions, want 27", c)
	}
}

// The month screen generates first, so it is right before the job runs.
func TestMonthGeneratesFirst(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	gym := f.insertRule(t, "Gym", 4000, f.cat(t, "health", "Fitness"), 1, "confirm", "2026-11-01")
	rent := f.insertRule(t, "Rent", 150000, f.cat(t, "housing", "Rent/Mortgage"), 1, "auto", "2026-12-01")

	m := decode[struct {
		PendingRecurringCount int64 `json:"pending_recurring_count"`
		Spending              struct {
			ActualCents int64 `json:"actual_cents"`
		} `json:"spending"`
	}](t, f.send(t, http.MethodGet, "/budget/months/2026-12", ""), http.StatusOK)
	if m.PendingRecurringCount != 2 || m.Spending.ActualCents != 150000 {
		t.Errorf("month = %+v, want 2 pending and rent in spending", m)
	}
	if got := summary(f.occurrences(t, gym)); got != "2026-11-01 pending, 2026-12-01 pending" {
		t.Errorf("gym = %s", got)
	}
	if got := summary(f.occurrences(t, rent)); got != "2026-12-01 confirmed" {
		t.Errorf("rent = %s", got)
	}
}

// The year view generates first too, so it never lags the month screen.
func TestYearGeneratesFirst(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	f.insertRule(t, "Rent", 150000, f.cat(t, "housing", "Rent/Mortgage"), 1, "auto", "2026-12-01")

	y := decode[struct {
		Spending struct {
			ActualCents [12]int64 `json:"actual_cents"`
		} `json:"spending"`
	}](t, f.send(t, http.MethodGet, "/budget/years/2026", ""), http.StatusOK)
	if y.Spending.ActualCents[11] != 150000 {
		t.Errorf("december spending = %d, want rent's 150000", y.Spending.ActualCents[11])
	}
}

// The background job generates for every household with an active rule.
func TestJob(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := newFixture(t, e.srv, store.HouseholdRoleOwner)
	b := newFixture(t, e.srv, store.HouseholdRoleOwner)
	aRule := a.insertRule(t, "Rent", 150000, a.cat(t, "housing", "Rent/Mortgage"), 1, "auto", "2026-12-01")
	bRule := b.insertRule(t, "Gym", 4000, b.cat(t, "health", "Fitness"), 1, "confirm", "2026-12-01")

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done := make(chan struct{})
	go func() {
		budget.RunJobs(ctx, budget.Deps{Pool: e.srv.Pool, Clock: e.clock})
		close(done)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for len(a.occurrences(t, aRule)) == 0 || len(b.occurrences(t, bRule)) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the job did not generate for both households")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if got := summary(a.occurrences(t, aRule)); got != "2026-12-01 confirmed" {
		t.Errorf("A = %s", got)
	}
	if got := summary(b.occurrences(t, bRule)); got != "2026-12-01 pending" {
		t.Errorf("B = %s", got)
	}
}

// Pausing adds what is due, then nothing. Resuming skips what was missed
// while paused and carries on from today.
func TestPauseResume(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rule := f.insertRule(t, "Gym", 4000, f.cat(t, "health", "Fitness"), 1, "confirm", "2026-11-01")
	path := "/budget/recurring/" + rule.String()

	// November and December were due but not generated yet; pausing adds
	// them first.
	paused := decode[recurring.Rule](t, f.send(t, http.MethodPost, path+"/pause", ""), http.StatusOK)
	if !paused.Paused || paused.PausedAt == nil || paused.NextDueOn != nil {
		t.Errorf("paused rule = %+v, want paused with no next date", paused)
	}
	if got := summary(f.occurrences(t, rule)); got != "2026-11-01 pending, 2026-12-01 pending" {
		t.Errorf("after pause = %s", got)
	}
	// Pausing again keeps the first pause time.
	again := decode[recurring.Rule](t, f.send(t, http.MethodPost, path+"/pause", ""), http.StatusOK)
	if !again.PausedAt.Equal(*paused.PausedAt) {
		t.Errorf("paused_at moved from %v to %v", paused.PausedAt, again.PausedAt)
	}

	// Three months pass. Nothing is added while paused.
	e.clock.setDate(t, "2027-03-01")
	if n, err := e.svc.GenerateDue(t.Context(), f.household, date("2027-03-01")); n != 0 || err != nil {
		t.Errorf("GenerateDue while paused = %d, %v", n, err)
	}
	if got := f.pendingCount(t, "2027-03"); got != 2 {
		t.Errorf("pending while paused = %d, want 2", got)
	}

	// Resume on March 1: January and February are skipped, March (today)
	// is due.
	resumed := decode[recurring.Rule](t, f.send(t, http.MethodPost, path+"/resume", ""), http.StatusOK)
	if resumed.Paused || resumed.PausedAt != nil || resumed.NextDueOn == nil || *resumed.NextDueOn != "2027-04-01" {
		t.Errorf("resumed rule = %+v, want active, next 2027-04-01", resumed)
	}
	if got := summary(f.occurrences(t, rule)); got != "2026-11-01 pending, 2026-12-01 pending, 2027-01-01 skipped, 2027-02-01 skipped, 2027-03-01 pending" {
		t.Errorf("after resume = %s", got)
	}
	// Resuming a rule that is not paused changes nothing.
	decode[recurring.Rule](t, f.send(t, http.MethodPost, path+"/resume", ""), http.StatusOK)
	if got := len(f.occurrences(t, rule)); got != 5 {
		t.Errorf("%d occurrences after a second resume, want 5", got)
	}
	if got := f.pending(t); len(got) != 3 {
		t.Errorf("pending = %+v, want 3", got)
	}

	for _, action := range []string{"/pause", "/resume"} {
		wantError(t, f.send(t, http.MethodPost, "/budget/recurring/"+uuid.NewString()+action, ""), http.StatusNotFound, "not_found")
	}
}

// Deleting a rule deletes its occurrences, pending ones included; the
// entries it added stay, unlinked.
func TestDeleteKeepsTransactions(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rent := f.createRule(t, ruleBody("Rent", 150000, f.cat(t, "housing", "Rent/Mortgage"), f.cash, 1, "auto", "2026-11-01", ""))
	gym := f.createRule(t, ruleBody("Gym", 4000, f.cat(t, "health", "Fitness"), f.cash, 1, "confirm", "2026-12-01", ""))
	txID := f.occurrences(t, rent.ID)[0].TransactionID.UUID

	if r := f.send(t, http.MethodDelete, "/budget/recurring/"+rent.ID.String(), ""); r.Status != http.StatusNoContent {
		t.Fatalf("delete = %d %s", r.Status, r.Body)
	}
	if r := f.send(t, http.MethodDelete, "/budget/recurring/"+gym.ID.String(), ""); r.Status != http.StatusNoContent {
		t.Fatalf("delete = %d %s", r.Status, r.Body)
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1", f.household); n != 2 {
		t.Errorf("%d transactions after delete, want rent's 2", n)
	}
	got := decode[transactions.Transaction](t, f.send(t, http.MethodGet, "/budget/transactions/"+txID.String(), ""), http.StatusOK)
	if got.Recurring != nil || got.AmountCents != -150000 {
		t.Errorf("rent entry after delete = %+v, want kept with no rule", got)
	}
	if n := f.count(t, "SELECT count(*) FROM recurring_occurrences WHERE household_id = $1", f.household); n != 0 {
		t.Errorf("%d occurrences left, want 0", n)
	}
	if rules := f.rules(t); len(rules) != 0 {
		t.Errorf("rules = %+v, want none", rules)
	}
	if p := f.pending(t); len(p) != 0 {
		t.Errorf("pending = %+v, want none", p)
	}
	wantError(t, f.send(t, http.MethodDelete, "/budget/recurring/"+rent.ID.String(), ""), http.StatusNotFound, "not_found")
	wantError(t, f.send(t, http.MethodDelete, "/budget/recurring/nope", ""), http.StatusNotFound, "not_found")
}

// Deleting an entry a rule added keeps the occurrence, so it is not added
// again.
func TestDeleteRecurringEntry(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rule := f.createRule(t, ruleBody("Rent", 150000, f.cat(t, "housing", "Rent/Mortgage"), f.cash, 1, "auto", "2026-12-01", ""))
	txID := f.occurrences(t, rule.ID)[0].TransactionID.UUID
	if r := f.send(t, http.MethodDelete, "/budget/transactions/"+txID.String(), ""); r.Status != http.StatusNoContent {
		t.Fatalf("delete entry = %d %s", r.Status, r.Body)
	}
	occ := f.occurrences(t, rule.ID)
	if len(occ) != 1 || occ[0].Status != "confirmed" || occ[0].TransactionID.Valid {
		t.Errorf("occurrence = %+v, want confirmed with no transaction", occ)
	}
	if n, err := e.svc.GenerateDue(t.Context(), f.household, date("2026-12-15")); n != 0 || err != nil {
		t.Errorf("GenerateDue = %d, %v, want 0", n, err)
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	insurance := f.cat(t, "transportation", "Car Insurance")
	f.createRule(t, ruleBody("rent", 150000, f.cat(t, "housing", "Rent/Mortgage"), f.cash, 1, "auto", "2026-12-01", ""))
	f.createRule(t, fmt.Sprintf(`{"name":"Car insurance","amount_cents":120000,"category_id":%q,"account_id":%q,"cadence":"yearly","day_of_month":29,"month_of_year":2,"starts_on":"2026-01-01","ends_on":"2030-12-31"}`, insurance, f.cash))
	f.createRule(t, ruleBody("Old gym", 4000, f.cat(t, "health", "Fitness"), f.cash, 1, "confirm", "2026-01-01", `,"ends_on":"2026-06-30"`))

	rules := f.rules(t)
	if len(rules) != 3 || rules[0].Name != "Car insurance" || rules[1].Name != "Old gym" || rules[2].Name != "rent" {
		t.Fatalf("rules = %+v, want by name, case ignored", rules)
	}
	ins := rules[0]
	if ins.Cadence != store.RecurringCadenceYearly || ins.MonthOfYear == nil || *ins.MonthOfYear != 2 || ins.DayOfMonth != 29 ||
		ins.Mode != store.RecurringModeConfirm || ins.EndsOn == nil || *ins.EndsOn != "2030-12-31" {
		t.Errorf("insurance = %+v (mode defaults to confirm)", ins)
	}
	// Feb 29 in 2027 lands on the 28th.
	if ins.NextDueOn == nil || *ins.NextDueOn != "2027-02-28" {
		t.Errorf("insurance next_due_on = %v, want 2027-02-28", ins.NextDueOn)
	}
	if rules[1].NextDueOn != nil {
		t.Errorf("ended rule next_due_on = %v, want null", *rules[1].NextDueOn)
	}
	if rules[2].NextDueOn == nil || *rules[2].NextDueOn != "2027-01-01" {
		t.Errorf("rent next_due_on = %v, want 2027-01-01", rules[2].NextDueOn)
	}
	// The ended rule only added what was due before its end.
	if got := len(f.occurrences(t, rules[1].ID)); got != 6 {
		t.Errorf("old gym has %d occurrences, want January to June", got)
	}
}

func TestCreateValidation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	other := newFixture(t, e.srv, store.HouseholdRoleOwner)
	gym := f.cat(t, "health", "Fitness")
	archived := f.cat(t, "personal", "Haircut")
	if _, err := e.srv.Pool.Exec(t.Context(), "UPDATE categories SET archived_at = now() WHERE id = $1", archived); err != nil {
		t.Fatal(err)
	}
	valid := func(extra string) string {
		return ruleBody("Gym", 4000, gym, f.cash, 1, "confirm", "2026-12-01", extra)
	}

	tests := []struct {
		name   string
		body   string
		fields []string
	}{
		{"no name", ruleBody("   ", 4000, gym, f.cash, 1, "confirm", "2026-12-01", ""), []string{"name"}},
		{"long name", ruleBody(strings.Repeat("a", 61), 4000, gym, f.cash, 1, "confirm", "2026-12-01", ""), []string{"name"}},
		{"zero amount", ruleBody("Gym", 0, gym, f.cash, 1, "confirm", "2026-12-01", ""), []string{"amount_cents"}},
		{"negative amount", ruleBody("Gym", -5, gym, f.cash, 1, "confirm", "2026-12-01", ""), []string{"amount_cents"}},
		{"huge amount", ruleBody("Gym", 100_000_001, gym, f.cash, 1, "confirm", "2026-12-01", ""), []string{"amount_cents"}},
		{"parent category", ruleBody("Gym", 4000, f.parent(t, "health"), f.cash, 1, "confirm", "2026-12-01", ""), []string{"category_id"}},
		{"archived subcategory", ruleBody("Gym", 4000, archived, f.cash, 1, "confirm", "2026-12-01", ""), []string{"category_id"}},
		{"another household's category", ruleBody("Gym", 4000, other.cat(t, "health", "Fitness"), f.cash, 1, "confirm", "2026-12-01", ""), []string{"category_id"}},
		{"another household's account", ruleBody("Gym", 4000, gym, other.cash, 1, "confirm", "2026-12-01", ""), []string{"account_id"}},
		{"day 0", ruleBody("Gym", 4000, gym, f.cash, 0, "confirm", "2026-12-01", ""), []string{"day_of_month"}},
		{"day 32", ruleBody("Gym", 4000, gym, f.cash, 32, "confirm", "2026-12-01", ""), []string{"day_of_month"}},
		{"bad mode", ruleBody("Gym", 4000, gym, f.cash, 1, "sometimes", "2026-12-01", ""), []string{"mode"}},
		{"no start", ruleBody("Gym", 4000, gym, f.cash, 1, "confirm", "", ""), []string{"starts_on"}},
		{"bad start", ruleBody("Gym", 4000, gym, f.cash, 1, "confirm", "12/01/2026", ""), []string{"starts_on"}},
		{"start too far back", ruleBody("Gym", 4000, gym, f.cash, 1, "confirm", "2016-12-14", ""), []string{"starts_on"}},
		{"start too far ahead", ruleBody("Gym", 4000, gym, f.cash, 1, "confirm", "2027-12-16", ""), []string{"starts_on"}},
		{"end before start", valid(`,"ends_on":"2026-11-30"`), []string{"ends_on"}},
		{"bad end", valid(`,"ends_on":"soon"`), []string{"ends_on"}},
		{"month on a monthly rule", valid(`,"month_of_year":3`), []string{"month_of_year"}},
		{"malformed ids", `{"name":"Gym","amount_cents":4000,"category_id":"x","account_id":"y","cadence":"monthly","day_of_month":1,"starts_on":"2026-12-01"}`, []string{"category_id", "account_id"}},
		{"missing ids", `{"name":"Gym","amount_cents":4000,"cadence":"monthly","day_of_month":1,"starts_on":"2026-12-01"}`, []string{"category_id", "account_id"}},
		{"no cadence", fmt.Sprintf(`{"name":"Gym","amount_cents":4000,"category_id":%q,"account_id":%q,"day_of_month":1,"starts_on":"2026-12-01"}`, gym, f.cash), []string{"cadence"}},
		{"bad cadence", fmt.Sprintf(`{"name":"Gym","amount_cents":4000,"category_id":%q,"account_id":%q,"cadence":"weekly","day_of_month":1,"starts_on":"2026-12-01"}`, gym, f.cash), []string{"cadence"}},
		{"yearly with no month", fmt.Sprintf(`{"name":"Gym","amount_cents":4000,"category_id":%q,"account_id":%q,"cadence":"yearly","day_of_month":1,"starts_on":"2026-12-01"}`, gym, f.cash), []string{"month_of_year"}},
		{"yearly month 13", fmt.Sprintf(`{"name":"Gym","amount_cents":4000,"category_id":%q,"account_id":%q,"cadence":"yearly","day_of_month":1,"month_of_year":13,"starts_on":"2026-12-01"}`, gym, f.cash), []string{"month_of_year"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantFields(t, f.send(t, http.MethodPost, "/budget/recurring", tt.body), tt.fields...)
		})
	}
	wantError(t, f.send(t, http.MethodPost, "/budget/recurring", `{"name":"Gym","extra":1}`), http.StatusBadRequest, "validation_failed")
	if rules := f.rules(t); len(rules) != 0 {
		t.Errorf("rules = %+v, want none created", rules)
	}
	// The edges of the start date range are fine.
	f.createRule(t, ruleBody("Old", 4000, gym, f.cash, 1, "confirm", "2016-12-15", ""))
	f.createRule(t, ruleBody("Later", 4000, gym, f.cash, 1, "confirm", "2027-12-15", ""))
}

// Edits apply from the next due date on; entries already added stay.
func TestPatch(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	gym := f.cat(t, "health", "Fitness")
	rule := f.createRule(t, ruleBody("Gym", 4000, gym, f.cash, 1, "auto", "2026-11-01", ""))
	path := "/budget/recurring/" + rule.ID.String()

	got := decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, fmt.Sprintf(`{"amount_cents":4500,"account_id":%q,"name":"Gym plus"}`, f.amex)), http.StatusOK)
	if got.AmountCents != 4500 || got.Account.ID != f.amex || got.Name != "Gym plus" || got.DayOfMonth != 1 || got.StartsOn != "2026-11-01" {
		t.Errorf("patched = %+v", got)
	}
	if !got.UpdatedAt.After(rule.UpdatedAt) {
		t.Error("updated_at did not move")
	}
	// November and December's entries keep the old amount.
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1 AND amount_cents = -4000 AND description = 'Gym'", f.household); n != 2 {
		t.Errorf("%d old entries unchanged, want 2", n)
	}
	// January's uses the new one.
	e.clock.setDate(t, "2027-01-01")
	f.pendingCount(t, "2027-01")
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1 AND amount_cents = -4500 AND description = 'Gym plus' AND occurred_on = '2027-01-01'", f.household); n != 1 {
		t.Errorf("%d new entries, want January's", n)
	}

	// Switching to yearly needs a month; switching back clears it.
	wantFields(t, f.send(t, http.MethodPatch, path, `{"cadence":"yearly"}`), "month_of_year")
	got = decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, `{"cadence":"yearly","month_of_year":6,"day_of_month":15}`), http.StatusOK)
	if got.Cadence != store.RecurringCadenceYearly || *got.MonthOfYear != 6 || *got.NextDueOn != "2027-06-15" {
		t.Errorf("yearly = %+v", got)
	}
	got = decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, `{"cadence":"monthly"}`), http.StatusOK)
	// January already has its entry, so the monthly schedule starts in
	// February.
	if got.Cadence != store.RecurringCadenceMonthly || got.MonthOfYear != nil || *got.NextDueOn != "2027-02-15" {
		t.Errorf("monthly again = %+v", got)
	}
	wantFields(t, f.send(t, http.MethodPatch, path, `{"month_of_year":3}`), "month_of_year")

	// ends_on can be set and cleared.
	got = decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, `{"ends_on":"2027-01-10"}`), http.StatusOK)
	if *got.EndsOn != "2027-01-10" || got.NextDueOn != nil {
		t.Errorf("ended = %+v", got)
	}
	got = decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, `{"ends_on":null}`), http.StatusOK)
	if got.EndsOn != nil || got.NextDueOn == nil {
		t.Errorf("end cleared = %+v", got)
	}
	got = decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, `{"mode":"confirm"}`), http.StatusOK)
	if got.Mode != store.RecurringModeConfirm {
		t.Errorf("mode = %s", got.Mode)
	}

	// Validation names the fields; nulls are refused where they mean
	// nothing.
	wantFields(t, f.send(t, http.MethodPatch, path, `{"name":null,"amount_cents":null,"cadence":null}`), "name", "amount_cents", "cadence")
	wantFields(t, f.send(t, http.MethodPatch, path, `{"amount_cents":0,"day_of_month":40,"ends_on":"2020-01-01"}`), "amount_cents", "day_of_month", "ends_on")
	wantFields(t, f.send(t, http.MethodPatch, path, fmt.Sprintf(`{"category_id":%q}`, f.parent(t, "health"))), "category_id")
	wantFields(t, f.send(t, http.MethodPatch, path, `{"category_id":"nope"}`), "category_id")

	// A rule whose subcategory was archived later can still be edited, as
	// long as the edit does not pick an archived one.
	if _, err := e.srv.Pool.Exec(t.Context(), "UPDATE categories SET archived_at = now() WHERE id = $1", gym); err != nil {
		t.Fatal(err)
	}
	got = decode[recurring.Rule](t, f.send(t, http.MethodPatch, path, `{"name":"Old gym"}`), http.StatusOK)
	if got.Name != "Old gym" || got.Category.ID != gym {
		t.Errorf("edit with an archived subcategory = %+v", got)
	}

	for _, id := range []string{uuid.NewString(), "nope"} {
		wantError(t, f.send(t, http.MethodPatch, "/budget/recurring/"+id, `{"name":"x"}`), http.StatusNotFound, "not_found")
	}
}

// Household B can neither see nor touch household A's rules and
// occurrences, and cannot point a rule at A's category or account.
// TestEditStartsNextPeriod checks that changing when a rule is due never
// adds a second entry to a month (or, for a yearly rule, a year) that
// already has one: the new schedule starts in the next period.
func TestEditStartsNextPeriod(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	f := newFixture(t, e.srv, store.HouseholdRoleOwner)
	rentCat := f.cat(t, "housing", "Rent/Mortgage")
	insurance := f.cat(t, "transportation", "Car Insurance")
	yearly := func(name string) recurring.Rule {
		return f.createRule(t, fmt.Sprintf(`{"name":%q,"amount_cents":120000,"category_id":%q,"account_id":%q,"cadence":"yearly","day_of_month":10,"month_of_year":3,"mode":"auto","starts_on":"2026-03-10"}`, name, insurance, f.cash))
	}
	rent := f.createRule(t, ruleBody("Rent", 150000, rentCat, f.cash, 1, "auto", "2026-10-01", ""))
	late := f.createRule(t, ruleBody("Storage", 5000, rentCat, f.cash, 25, "auto", "2026-11-25", ""))
	car := yearly("Car insurance")
	boat := yearly("Boat insurance")
	gym := f.createRule(t, ruleBody("Gym", 4000, rentCat, f.cash, 1, "auto", "2026-12-01", ""))
	e.clock.setDate(t, "2026-12-20")

	patch := func(r recurring.Rule, body, wantNext string) {
		t.Helper()
		got := decode[recurring.Rule](t, f.send(t, http.MethodPatch, "/budget/recurring/"+r.ID.String(), body), http.StatusOK)
		if got.NextDueOn == nil || *got.NextDueOn != wantNext {
			t.Errorf("%s after %s: next_due_on = %v, want %s", r.Name, body, got.NextDueOn, wantNext)
		}
	}
	// Rent moves from the 1st to the 15th after December's was added: the
	// 15th starts in January.
	patch(rent, `{"day_of_month":15}`, "2027-01-15")
	// An edit that leaves the day alone keeps that.
	patch(rent, `{"name":"Rent"}`, "2027-01-15")
	// Storage moves from the 25th to the 15th before December's was due:
	// December gets its entry on the 15th, today.
	patch(late, `{"day_of_month":15}`, "2027-01-15")
	// A yearly bill paid in March 2026 moves to November: the next is
	// November 2027.
	patch(car, `{"month_of_year":11}`, "2027-11-10")
	// Yearly to monthly: 2026 is paid, so it starts in January.
	patch(boat, `{"cadence":"monthly"}`, "2027-01-10")
	// Monthly to yearly in the same month: December is paid, so the next
	// December 15 is a year away.
	patch(gym, `{"cadence":"yearly","month_of_year":12,"day_of_month":15}`, "2027-12-15")

	// The job on New Year's Eve adds nothing more.
	if n, err := e.svc.GenerateDue(t.Context(), f.household, date("2026-12-31")); err != nil || n != 0 {
		t.Errorf("GenerateDue on December 31 = %d, %v, want 0", n, err)
	}
	for _, c := range []struct {
		rule recurring.Rule
		want string
	}{
		{rent, "2026-10-01 confirmed, 2026-11-01 confirmed, 2026-12-01 confirmed"},
		{late, "2026-11-25 confirmed, 2026-12-15 confirmed"},
		{car, "2026-03-10 confirmed"},
		{boat, "2026-03-10 confirmed"},
		{gym, "2026-12-01 confirmed"},
	} {
		if got := summary(f.occurrences(t, c.rule.ID)); got != c.want {
			t.Errorf("%s occurrences = %s, want %s", c.rule.Name, got, c.want)
		}
	}
	if n := f.count(t, "SELECT count(*) FROM transactions WHERE household_id = $1 AND description = 'Rent' AND occurred_on >= '2026-12-01'", f.household); n != 1 {
		t.Errorf("%d December rents, want 1", n)
	}

	// The new schedules run from there.
	e.clock.setDate(t, "2027-01-15")
	f.pendingCount(t, "2027-01")
	for _, c := range []struct {
		rule recurring.Rule
		want string
	}{
		{rent, "2026-10-01 confirmed, 2026-11-01 confirmed, 2026-12-01 confirmed, 2027-01-15 confirmed"},
		{boat, "2026-03-10 confirmed, 2027-01-10 confirmed"},
	} {
		if got := summary(f.occurrences(t, c.rule.ID)); got != c.want {
			t.Errorf("%s occurrences in January = %s, want %s", c.rule.Name, got, c.want)
		}
	}
}

func TestCrossHousehold(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := newFixture(t, e.srv, store.HouseholdRoleOwner)
	b := newFixture(t, e.srv, store.HouseholdRoleOwner)
	aGym := a.cat(t, "health", "Fitness")
	rule := a.createRule(t, ruleBody("Gym", 4000, aGym, a.cash, 1, "confirm", "2026-10-01", ""))
	path := "/budget/recurring/" + rule.ID.String()
	oct := "/budget/recurring/occurrences/" + a.pendingID(t, rule.ID, "2026-10-01").String()
	nov := "/budget/recurring/occurrences/" + a.pendingID(t, rule.ID, "2026-11-01").String()

	wantError(t, b.send(t, http.MethodPatch, path, `{"name":"mine"}`), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodPost, path+"/pause", ""), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodPost, path+"/resume", ""), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodDelete, path, ""), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodPost, oct+"/confirm", ""), http.StatusNotFound, "not_found")
	wantError(t, b.send(t, http.MethodPost, nov+"/skip", ""), http.StatusNotFound, "not_found")
	if rules := b.rules(t); len(rules) != 0 {
		t.Errorf("B rules = %+v", rules)
	}
	if p := b.pending(t); len(p) != 0 {
		t.Errorf("B pending = %+v", p)
	}
	if got := b.pendingCount(t, "2026-12"); got != 0 {
		t.Errorf("B pending_recurring_count = %d", got)
	}

	// B cannot use A's category or account, on create or edit.
	bGym := b.cat(t, "health", "Fitness")
	wantFields(t, b.send(t, http.MethodPost, "/budget/recurring", ruleBody("Gym", 4000, aGym, b.cash, 1, "confirm", "2026-12-01", "")), "category_id")
	wantFields(t, b.send(t, http.MethodPost, "/budget/recurring", ruleBody("Gym", 4000, bGym, a.cash, 1, "confirm", "2026-12-01", "")), "account_id")
	bRule := b.createRule(t, ruleBody("Gym", 4000, bGym, b.cash, 1, "confirm", "2026-12-01", ""))
	wantFields(t, b.send(t, http.MethodPatch, "/budget/recurring/"+bRule.ID.String(), fmt.Sprintf(`{"category_id":%q}`, aGym)), "category_id")
	wantFields(t, b.send(t, http.MethodPatch, "/budget/recurring/"+bRule.ID.String(), fmt.Sprintf(`{"account_id":%q}`, a.cash)), "account_id")
	// Nor confirm its own occurrence into A's account.
	bDec := "/budget/recurring/occurrences/" + b.pendingID(t, bRule.ID, "2026-12-01").String()
	wantFields(t, b.send(t, http.MethodPost, bDec+"/confirm", fmt.Sprintf(`{"account_id":%q}`, a.cash)), "account_id")

	// Generating for B touches nothing of A's.
	if _, err := e.svc.GenerateDue(t.Context(), b.household, date("2027-03-01")); err != nil {
		t.Fatal(err)
	}

	// A's rule and occurrences are untouched.
	if rules := a.rules(t); len(rules) != 1 || rules[0].Name != "Gym" || rules[0].Paused {
		t.Errorf("A rules = %+v", rules)
	}
	if got := summary(a.occurrences(t, rule.ID)); got != "2026-10-01 pending, 2026-11-01 pending, 2026-12-01 pending" {
		t.Errorf("A occurrences = %s", got)
	}
	if p := a.pending(t); len(p) != 3 {
		t.Errorf("A pending = %d, want 3", len(p))
	}
}

func TestViewer(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	v := newFixture(t, e.srv, store.HouseholdRoleViewer)
	gym := v.cat(t, "health", "Fitness")
	rule := v.insertRule(t, "Gym", 4000, gym, 1, "confirm", "2026-12-01")
	// Reading the month generates, for viewers too: it is the app's own
	// bookkeeping, not the viewer's write.
	if got := v.pendingCount(t, "2026-12"); got != 1 {
		t.Fatalf("pending_recurring_count = %d, want 1", got)
	}
	path := "/budget/recurring/" + rule.String()
	occ := "/budget/recurring/occurrences/" + v.pendingID(t, rule, "2026-12-01").String()

	for _, c := range []struct{ method, path, body string }{
		{http.MethodPost, "/budget/recurring", ruleBody("Gym", 4000, gym, v.cash, 1, "confirm", "2026-12-01", "")},
		{http.MethodPatch, path, `{"name":"x"}`},
		{http.MethodPost, path + "/pause", ""},
		{http.MethodPost, path + "/resume", ""},
		{http.MethodDelete, path, ""},
		{http.MethodPost, occ + "/confirm", ""},
		{http.MethodPost, occ + "/skip", ""},
	} {
		wantError(t, v.send(t, c.method, c.path, c.body), http.StatusForbidden, "forbidden")
	}
	// Reads work.
	if rules := v.rules(t); len(rules) != 1 || rules[0].Name != "Gym" || rules[0].Paused {
		t.Errorf("viewer rules = %+v", rules)
	}
	if p := v.pending(t); len(p) != 1 {
		t.Errorf("viewer pending = %+v", p)
	}
	if got := summary(v.occurrences(t, rule)); got != "2026-12-01 pending" {
		t.Errorf("occurrences = %s", got)
	}
}

func TestNeedsSession(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	id := uuid.NewString()
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/budget/recurring"},
		{http.MethodGet, "/budget/recurring/pending"},
		{http.MethodPost, "/budget/recurring"},
		{http.MethodPatch, "/budget/recurring/" + id},
		{http.MethodPost, "/budget/recurring/" + id + "/pause"},
		{http.MethodPost, "/budget/recurring/" + id + "/resume"},
		{http.MethodDelete, "/budget/recurring/" + id},
		{http.MethodPost, "/budget/recurring/occurrences/" + id + "/confirm"},
		{http.MethodPost, "/budget/recurring/occurrences/" + id + "/skip"},
	} {
		wantError(t, send(t, e.srv, nil, c.method, c.path, ""), http.StatusUnauthorized, "unauthenticated")
	}
}

// The database itself refuses a rule or occurrence that points into
// another household, even if a service check were missed.
func TestForeignKeysStayInHousehold(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := newFixture(t, e.srv, store.HouseholdRoleOwner)
	b := newFixture(t, e.srv, store.HouseholdRoleOwner)
	aRule := a.insertRule(t, "Gym", 4000, a.cat(t, "health", "Fitness"), 1, "confirm", "2026-12-01")
	insert := `INSERT INTO recurring_rules
		(household_id, name, amount_cents, category_id, account_id, cadence, day_of_month, starts_on)
		VALUES ($1, 'x', 1, $2, $3, 'monthly', 1, '2026-12-01')`
	for name, c := range map[string]struct {
		sql  string
		args []any
	}{
		"rule with A's category": {insert, []any{b.household, a.cat(t, "health", "Fitness"), b.cash}},
		"rule with A's account":  {insert, []any{b.household, b.cat(t, "health", "Fitness"), a.cash}},
		"occurrence of A's rule": {`INSERT INTO recurring_occurrences (household_id, rule_id, due_on, status) VALUES ($1, $2, '2026-12-01', 'pending')`, []any{b.household, aRule}},
	} {
		_, err := e.srv.Pool.Exec(t.Context(), c.sql, c.args...)
		if err == nil || !strings.Contains(err.Error(), "23503") {
			t.Errorf("%s: err = %v, want a foreign key violation", name, err)
		}
	}
}
