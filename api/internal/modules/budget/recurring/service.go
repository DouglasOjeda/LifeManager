// Package recurring stores rules for repeating expenses and income (rent,
// subscriptions, a yearly insurance bill) and turns each due date into an
// occurrence. An auto rule's occurrence gets its transaction right away; a
// confirm rule's waits as pending for a one tap confirm (or skip).
//
// Rules for when things happen (ticket 026):
//
//   - Generation runs from the hourly job, before the month overview, and
//     right after a rule is created, edited or resumed. For each rule not
//     paused it adds every due date from the day after its latest
//     occurrence (or its start) through today, oldest first, at most
//     MaxCatchUp per run; the next run carries on from there.
//   - One occurrence per rule and date, enforced by a unique key, so running
//     generation twice or at the same time adds nothing new.
//   - Edits apply from the next period on: the month (or, for a yearly
//     rule, the year) after the latest occurrence. So moving the day or
//     month never adds a second entry to a month or year that has one, and
//     a yearly rule switched to monthly starts in the next year. Entries
//     already added are not touched. A pending occurrence is confirmed
//     with the rule as it is when confirmed.
//   - Pausing first adds what is due through today, then stops generation.
//     Resuming marks the due dates missed while paused as skipped, so a
//     paused subscription does not come back with a pile of charges.
package recurring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/transactions"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/httpx"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

const (
	// MaxNameLen is in characters. The name becomes the entry's
	// description.
	MaxNameLen = 60
	// MaxCatchUp is the most occurrences one run adds for one rule, so a
	// rule that starts years ago does not add them all in one request.
	MaxCatchUp = 24
	// maxResumeSkips bounds the skipped rows resuming writes. Start dates
	// are at most transactions.MaxPastYears back, so it is never reached
	// in practice.
	maxResumeSkips = 1000
)

var (
	errRuleNotFound       = httpx.WithMessage(httpx.ErrNotFound, "recurring rule not found")
	errOccurrenceNotFound = httpx.WithMessage(httpx.ErrNotFound, "occurrence not found")
	errNotPending         = httpx.WithMessage(httpx.ErrConflict, "this occurrence is already confirmed or skipped")
)

// Rule is a recurring rule as the API returns it.
type Rule struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// AmountCents is always positive; Kind says whether it is spent or
	// earned.
	AmountCents int64                    `json:"amount_cents"`
	Kind        store.CategoryKind       `json:"kind"`
	Category    transactions.CategoryRef `json:"category"`
	Account     transactions.AccountRef  `json:"account"`
	Cadence     store.RecurringCadence   `json:"cadence"`
	DayOfMonth  int16                    `json:"day_of_month"`
	// MonthOfYear is set for yearly rules only.
	MonthOfYear *int16              `json:"month_of_year"`
	Mode        store.RecurringMode `json:"mode"`
	StartsOn    string              `json:"starts_on"`
	EndsOn      *string             `json:"ends_on"`
	Paused      bool                `json:"paused"`
	PausedAt    *time.Time          `json:"paused_at"`
	// NextDueOn is the first due date from today on that has no occurrence
	// yet. Null when the rule is paused or has ended.
	NextDueOn *string   `json:"next_due_on"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RuleRef names the rule an occurrence belongs to.
type RuleRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// Pending is an occurrence waiting for a confirm, with what confirming it
// as is would add: the rule's current amount, subcategory and account.
type Pending struct {
	ID          uuid.UUID                `json:"id"`
	DueOn       string                   `json:"due_on"`
	Rule        RuleRef                  `json:"rule"`
	AmountCents int64                    `json:"amount_cents"`
	Kind        store.CategoryKind       `json:"kind"`
	Category    transactions.CategoryRef `json:"category"`
	Account     transactions.AccountRef  `json:"account"`
}

func dateString(d pgtype.Date) string {
	return d.Time.Format(time.DateOnly)
}

func pgDate(t time.Time) pgtype.Date {
	return pgtype.Date{Time: t, Valid: true}
}

func scheduleOf(r store.GetRecurringRuleRow) Schedule {
	s := Schedule{
		Cadence:  r.Cadence,
		Day:      int(r.DayOfMonth),
		StartsOn: r.StartsOn.Time,
	}
	if r.MonthOfYear.Valid {
		s.Month = time.Month(r.MonthOfYear.Int16)
	}
	if r.EndsOn.Valid {
		end := r.EndsOn.Time
		s.EndsOn = &end
	}
	return s
}

// nextFrom is the first date that may still get an occurrence: the latest
// of the start date, the day after the latest occurrence, and the floor an
// edit set.
func nextFrom(r store.GetRecurringRuleRow, last pgtype.Date) time.Time {
	from := r.StartsOn.Time
	if last.Valid && !last.Time.Before(from) {
		from = last.Time.AddDate(0, 0, 1)
	}
	if r.ScheduleFrom.Valid && r.ScheduleFrom.Time.After(from) {
		from = r.ScheduleFrom.Time
	}
	return from
}

// periodAfter is the first day of the month after last's month, or for
// yearly, January 1 of the year after.
func periodAfter(last time.Time, cadence store.RecurringCadence) time.Time {
	if cadence == store.RecurringCadenceYearly {
		return time.Date(last.Year()+1, time.January, 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(last.Year(), last.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

// scheduleFloor is where an edited rule's schedule may start: the period
// after the latest occurrence, in the cadence that made it, so the edit
// never adds a second entry to that month or year. A floor already past
// the latest occurrence was set by an earlier edit from that same
// occurrence, back when the rule still had the cadence that made it, so it
// stays. With no occurrence yet there is nothing to protect.
func scheduleFloor(cur store.GetRecurringRuleRow, last pgtype.Date) pgtype.Date {
	switch {
	case !last.Valid:
		return cur.ScheduleFrom
	case cur.ScheduleFrom.Valid && cur.ScheduleFrom.Time.After(last.Time):
		return cur.ScheduleFrom
	}
	return pgDate(periodAfter(last.Time, cur.Cadence))
}

func ruleFromRow(r store.GetRecurringRuleRow, last pgtype.Date, today time.Time) Rule {
	out := Rule{
		ID:          r.ID,
		Name:        r.Name,
		AmountCents: r.AmountCents,
		Kind:        r.CategoryKind,
		Category: transactions.CategoryRef{
			ID:         r.CategoryID,
			Name:       r.CategoryName,
			ParentID:   r.ParentID,
			ParentName: r.ParentName,
		},
		Account: transactions.AccountRef{
			ID:   r.AccountID,
			Name: r.AccountName,
			Type: r.AccountType,
		},
		Cadence:    r.Cadence,
		DayOfMonth: r.DayOfMonth,
		Mode:       r.Mode,
		StartsOn:   dateString(r.StartsOn),
		Paused:     r.PausedAt != nil,
		PausedAt:   r.PausedAt,
		CreatedAt:  r.CreatedAt,
		UpdatedAt:  r.UpdatedAt,
	}
	if r.MonthOfYear.Valid {
		m := r.MonthOfYear.Int16
		out.MonthOfYear = &m
	}
	if r.EndsOn.Valid {
		e := dateString(r.EndsOn)
		out.EndsOn = &e
	}
	if !out.Paused {
		from := nextFrom(r, last)
		if from.Before(today) {
			from = today
		}
		if next, ok := scheduleOf(r).Next(from); ok {
			n := next.Format(time.DateOnly)
			out.NextDueOn = &n
		}
	}
	return out
}

// Service runs recurring actions. Every method takes the household id from
// the session (or the job's household list) and only ever touches that
// household's rows.
type Service struct {
	pool  *pgxpool.Pool
	q     *store.Queries
	clock clock.Clock
	txns  *transactions.Service
}

// NewService returns a Service on pool. clk says what "today" is.
func NewService(pool *pgxpool.Pool, clk clock.Clock) *Service {
	q := store.New(pool)
	return &Service{pool: pool, q: q, clock: clk, txns: transactions.NewService(q, clk)}
}

// List returns the household's rules by name.
func (s *Service) List(ctx context.Context, householdID uuid.UUID) ([]Rule, error) {
	rows, err := s.q.ListRecurringRules(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("listing recurring rules: %w", err)
	}
	lastRows, err := s.q.LastOccurrenceDueByRule(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("loading latest occurrences: %w", err)
	}
	last := make(map[uuid.UUID]pgtype.Date, len(lastRows))
	for _, r := range lastRows {
		last[r.RuleID] = r.DueOn
	}
	today := clock.Today(s.clock)
	out := make([]Rule, 0, len(rows))
	for _, r := range rows {
		out = append(out, ruleFromRow(store.GetRecurringRuleRow(r), last[r.ID], today))
	}
	return out, nil
}

// Get returns one rule, or not found when it is not in the household.
func (s *Service) Get(ctx context.Context, householdID, id uuid.UUID) (Rule, error) {
	return s.get(ctx, s.q, householdID, id)
}

func (s *Service) get(ctx context.Context, q *store.Queries, householdID, id uuid.UUID) (Rule, error) {
	r, err := q.GetRecurringRule(ctx, store.GetRecurringRuleParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Rule{}, errRuleNotFound
	case err != nil:
		return Rule{}, fmt.Errorf("loading recurring rule: %w", err)
	}
	last, err := lastDue(ctx, q, householdID, id)
	if err != nil {
		return Rule{}, err
	}
	return ruleFromRow(r, last, clock.Today(s.clock)), nil
}

func lastDue(ctx context.Context, q *store.Queries, householdID, ruleID uuid.UUID) (pgtype.Date, error) {
	rows, err := q.LastOccurrenceDue(ctx, store.LastOccurrenceDueParams{HouseholdID: householdID, RuleID: ruleID})
	if err != nil {
		return pgtype.Date{}, fmt.Errorf("loading latest occurrence: %w", err)
	}
	if len(rows) == 0 {
		return pgtype.Date{}, nil
	}
	return rows[0], nil
}

// RuleParams is a whole rule, for create. AmountCents is positive; the sign
// comes from the subcategory's kind. Dates are YYYY-MM-DD.
type RuleParams struct {
	Name        string
	AmountCents int64
	CategoryID  uuid.UUID
	AccountID   uuid.UUID
	Cadence     store.RecurringCadence
	DayOfMonth  int
	MonthOfYear *int
	// Mode "" means confirm.
	Mode     store.RecurringMode
	StartsOn string
	EndsOn   *string
}

// Create adds a rule and then generates what is already due under it.
func (s *Service) Create(ctx context.Context, householdID uuid.UUID, p RuleParams) (Rule, error) {
	if p.Mode == "" {
		p.Mode = store.RecurringModeConfirm
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		ok, err := s.check(ctx, q, householdID, &p, nil)
		if err != nil {
			return err
		}
		id, err = q.CreateRecurringRule(ctx, store.CreateRecurringRuleParams{
			HouseholdID: householdID,
			Name:        p.Name,
			AmountCents: p.AmountCents,
			CategoryID:  p.CategoryID,
			AccountID:   p.AccountID,
			Cadence:     p.Cadence,
			DayOfMonth:  ok.day,
			MonthOfYear: ok.month,
			Mode:        p.Mode,
			StartsOn:    ok.startsOn,
			EndsOn:      ok.endsOn,
		})
		if err != nil {
			return fmt.Errorf("creating recurring rule: %w", err)
		}
		_, err = s.generateRule(ctx, q, householdID, id, clock.Today(s.clock), MaxCatchUp)
		return err
	})
	if err != nil {
		return Rule{}, err
	}
	return s.Get(ctx, householdID, id)
}

// UpdateParams changes some fields of a rule; a nil field is kept.
// ClearMonth and ClearEndsOn set those to null. Switching the cadence to
// monthly clears the month by itself.
type UpdateParams struct {
	Name        *string
	AmountCents *int64
	CategoryID  *uuid.UUID
	AccountID   *uuid.UUID
	Cadence     *store.RecurringCadence
	DayOfMonth  *int
	MonthOfYear *int
	ClearMonth  bool
	Mode        *store.RecurringMode
	StartsOn    *string
	EndsOn      *string
	ClearEndsOn bool
}

// Update changes the given fields of a rule. It applies from the period
// after the latest occurrence (see scheduleFloor): entries already added
// stay as they are.
func (s *Service) Update(ctx context.Context, householdID, id uuid.UUID, p UpdateParams) (Rule, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := q.GetRecurringRuleForUpdate(ctx, store.GetRecurringRuleForUpdateParams{ID: id, HouseholdID: householdID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return errRuleNotFound
		case err != nil:
			return fmt.Errorf("loading recurring rule: %w", err)
		}
		row := store.GetRecurringRuleRow(cur)
		r := paramsFromRow(row)
		r.apply(p)
		ok, err := s.check(ctx, q, householdID, &r, &row)
		if err != nil {
			return err
		}
		last, err := lastDue(ctx, q, householdID, id)
		if err != nil {
			return err
		}
		if _, err := q.UpdateRecurringRule(ctx, store.UpdateRecurringRuleParams{
			ID:           id,
			HouseholdID:  householdID,
			Name:         r.Name,
			AmountCents:  r.AmountCents,
			CategoryID:   r.CategoryID,
			AccountID:    r.AccountID,
			Cadence:      r.Cadence,
			DayOfMonth:   ok.day,
			MonthOfYear:  ok.month,
			Mode:         r.Mode,
			StartsOn:     ok.startsOn,
			EndsOn:       ok.endsOn,
			ScheduleFrom: scheduleFloor(row, last),
		}); err != nil {
			return fmt.Errorf("updating recurring rule: %w", err)
		}
		_, err = s.generateRule(ctx, q, householdID, id, clock.Today(s.clock), MaxCatchUp)
		return err
	})
	if err != nil {
		return Rule{}, err
	}
	return s.Get(ctx, householdID, id)
}

func paramsFromRow(r store.GetRecurringRuleRow) RuleParams {
	p := RuleParams{
		Name:        r.Name,
		AmountCents: r.AmountCents,
		CategoryID:  r.CategoryID,
		AccountID:   r.AccountID,
		Cadence:     r.Cadence,
		DayOfMonth:  int(r.DayOfMonth),
		Mode:        r.Mode,
		StartsOn:    dateString(r.StartsOn),
	}
	if r.MonthOfYear.Valid {
		m := int(r.MonthOfYear.Int16)
		p.MonthOfYear = &m
	}
	if r.EndsOn.Valid {
		e := dateString(r.EndsOn)
		p.EndsOn = &e
	}
	return p
}

func (r *RuleParams) apply(p UpdateParams) {
	if p.Name != nil {
		r.Name = *p.Name
	}
	if p.AmountCents != nil {
		r.AmountCents = *p.AmountCents
	}
	if p.CategoryID != nil {
		r.CategoryID = *p.CategoryID
	}
	if p.AccountID != nil {
		r.AccountID = *p.AccountID
	}
	if p.Cadence != nil {
		r.Cadence = *p.Cadence
		if r.Cadence == store.RecurringCadenceMonthly && p.MonthOfYear == nil {
			r.MonthOfYear = nil
		}
	}
	if p.DayOfMonth != nil {
		r.DayOfMonth = *p.DayOfMonth
	}
	switch {
	case p.ClearMonth:
		r.MonthOfYear = nil
	case p.MonthOfYear != nil:
		r.MonthOfYear = p.MonthOfYear
	}
	if p.Mode != nil {
		r.Mode = *p.Mode
	}
	if p.StartsOn != nil {
		r.StartsOn = *p.StartsOn
	}
	switch {
	case p.ClearEndsOn:
		r.EndsOn = nil
	case p.EndsOn != nil:
		r.EndsOn = p.EndsOn
	}
}

// checkedRule is what check works out for the database.
type checkedRule struct {
	day      int16
	month    pgtype.Int2
	startsOn pgtype.Date
	endsOn   pgtype.Date
}

// check validates r and trims its name in place. cur is the stored rule for
// an update and nil for a create. As with entries, the subcategory, the
// account and the start date are checked on create and when an update
// changes them, so a rule whose subcategory was archived later can still
// be edited. Problems come back as one validation error naming every
// field.
func (s *Service) check(ctx context.Context, q *store.Queries, householdID uuid.UUID, r *RuleParams, cur *store.GetRecurringRuleRow) (checkedRule, error) {
	var out checkedRule
	fields := map[string]string{}

	r.Name = transactions.CheckText("name", r.Name, MaxNameLen, fields)
	if r.Name == "" && fields["name"] == "" {
		fields["name"] = "required"
	}
	transactions.CheckAmount("amount_cents", r.AmountCents, fields)

	if cur == nil || r.CategoryID != cur.CategoryID {
		if _, err := transactions.CheckCategory(ctx, q, householdID, r.CategoryID, fields); err != nil {
			return checkedRule{}, err
		}
	}
	if cur == nil || r.AccountID != cur.AccountID {
		if err := transactions.CheckAccount(ctx, q, householdID, r.AccountID, fields); err != nil {
			return checkedRule{}, err
		}
	}

	switch r.Cadence {
	case store.RecurringCadenceMonthly:
		if r.MonthOfYear != nil {
			fields["month_of_year"] = "only yearly rules have a month"
		}
	case store.RecurringCadenceYearly:
		switch {
		case r.MonthOfYear == nil:
			fields["month_of_year"] = "required for a yearly rule"
		case *r.MonthOfYear < 1 || *r.MonthOfYear > 12:
			fields["month_of_year"] = "must be from 1 to 12"
		default:
			out.month = pgtype.Int2{Int16: int16(*r.MonthOfYear), Valid: true} //nolint:gosec // G115: checked 1..12
		}
	case "":
		fields["cadence"] = "required"
	default:
		fields["cadence"] = "must be monthly or yearly"
	}
	if r.DayOfMonth < 1 || r.DayOfMonth > 31 {
		fields["day_of_month"] = "must be from 1 to 31"
	} else {
		out.day = int16(r.DayOfMonth) //nolint:gosec // G115: checked 1..31
	}
	switch r.Mode {
	case store.RecurringModeAuto, store.RecurringModeConfirm:
	default:
		fields["mode"] = "must be auto or confirm"
	}

	today := clock.Today(s.clock)
	startChanged := cur == nil || r.StartsOn != dateString(cur.StartsOn)
	start, startOK := transactions.CheckDate("starts_on", r.StartsOn, today, startChanged, fields)
	if startOK {
		out.startsOn = pgDate(start)
	}
	if r.EndsOn != nil {
		end, ok := transactions.CheckDate("ends_on", *r.EndsOn, today, false, fields)
		switch {
		case !ok:
		case startOK && end.Before(start):
			fields["ends_on"] = "must not be before starts_on"
		default:
			out.endsOn = pgDate(end)
		}
	}

	if len(fields) > 0 {
		return checkedRule{}, httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
	}
	return out, nil
}

// Pause stops a rule from adding anything. What is due through today is
// added first, so pausing never loses an entry that was already due.
func (s *Service) Pause(ctx context.Context, householdID, id uuid.UUID) (Rule, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// generateRule locks the rule, so nothing generates in between.
		if _, err := s.generateRule(ctx, q, householdID, id, clock.Today(s.clock), MaxCatchUp); err != nil {
			return err
		}
		return setPaused(ctx, q, householdID, id, true)
	})
	if err != nil {
		return Rule{}, err
	}
	return s.Get(ctx, householdID, id)
}

// Resume starts a paused rule again. The due dates it missed while paused,
// up to yesterday, are recorded as skipped; anything due today is added as
// usual. Resuming a rule that is not paused changes nothing.
func (s *Service) Resume(ctx context.Context, householdID, id uuid.UUID) (Rule, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := q.GetRecurringRuleForUpdate(ctx, store.GetRecurringRuleForUpdateParams{ID: id, HouseholdID: householdID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return errRuleNotFound
		case err != nil:
			return fmt.Errorf("loading recurring rule: %w", err)
		case cur.PausedAt == nil:
			return nil
		}
		row := store.GetRecurringRuleRow(cur)
		last, err := lastDue(ctx, q, householdID, id)
		if err != nil {
			return err
		}
		today := clock.Today(s.clock)
		for _, d := range scheduleOf(row).DueDates(nextFrom(row, last), today.AddDate(0, 0, -1), maxResumeSkips) {
			if _, err := insertOccurrence(ctx, q, householdID, id, d, store.OccurrenceStatusSkipped); err != nil {
				return err
			}
		}
		if err := setPaused(ctx, q, householdID, id, false); err != nil {
			return err
		}
		_, err = s.generateRule(ctx, q, householdID, id, today, MaxCatchUp)
		return err
	})
	if err != nil {
		return Rule{}, err
	}
	return s.Get(ctx, householdID, id)
}

func setPaused(ctx context.Context, q *store.Queries, householdID, id uuid.UUID, paused bool) error {
	n, err := q.SetRecurringRulePaused(ctx, store.SetRecurringRulePausedParams{ID: id, HouseholdID: householdID, Paused: paused})
	switch {
	case err != nil:
		return fmt.Errorf("pausing or resuming recurring rule: %w", err)
	case n == 0:
		return errRuleNotFound
	}
	return nil
}

// Delete removes a rule with its occurrences, pending ones included. The
// entries it added stay; they just no longer point at a rule.
func (s *Service) Delete(ctx context.Context, householdID, id uuid.UUID) error {
	n, err := s.q.DeleteRecurringRule(ctx, store.DeleteRecurringRuleParams{ID: id, HouseholdID: householdID})
	switch {
	case err != nil:
		return fmt.Errorf("deleting recurring rule: %w", err)
	case n == 0:
		return errRuleNotFound
	}
	return nil
}

// Pending lists the occurrences waiting for a confirm, oldest first.
func (s *Service) Pending(ctx context.Context, householdID uuid.UUID) ([]Pending, error) {
	rows, err := s.q.ListPendingOccurrences(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("listing pending occurrences: %w", err)
	}
	out := make([]Pending, 0, len(rows))
	for _, r := range rows {
		out = append(out, Pending{
			ID:          r.ID,
			DueOn:       dateString(r.DueOn),
			Rule:        RuleRef{ID: r.RuleID, Name: r.RuleName},
			AmountCents: r.AmountCents,
			Kind:        r.CategoryKind,
			Category: transactions.CategoryRef{
				ID:         r.CategoryID,
				Name:       r.CategoryName,
				ParentID:   r.ParentID,
				ParentName: r.ParentName,
			},
			Account: transactions.AccountRef{ID: r.AccountID, Name: r.AccountName, Type: r.AccountType},
		})
	}
	return out, nil
}

// ConfirmParams adjusts the entry a confirm adds. A nil field takes the
// rule's value (or the due date).
type ConfirmParams struct {
	AmountCents *int64
	OccurredOn  *string
	AccountID   *uuid.UUID
}

// Confirm adds the entry for a pending occurrence and marks it confirmed,
// both in one database transaction. userID is who confirmed it. It is a
// conflict when the occurrence is no longer pending.
func (s *Service) Confirm(ctx context.Context, householdID, userID, id uuid.UUID, p ConfirmParams) (transactions.Transaction, error) {
	var txnID uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		occ, err := resolve(ctx, q, householdID, id, store.OccurrenceStatusConfirmed)
		if err != nil {
			return err
		}
		rule, err := q.GetRecurringRule(ctx, store.GetRecurringRuleParams{ID: occ.RuleID, HouseholdID: householdID})
		if err != nil {
			return fmt.Errorf("loading the occurrence's rule: %w", err)
		}

		fields := map[string]string{}
		amount, occurredOn, accountID := rule.AmountCents, occ.DueOn, rule.AccountID
		if p.AmountCents != nil {
			amount = *p.AmountCents
			transactions.CheckAmount("amount_cents", amount, fields)
		}
		if p.OccurredOn != nil {
			if d, ok := transactions.CheckDate("occurred_on", *p.OccurredOn, clock.Today(s.clock), true, fields); ok {
				occurredOn = pgDate(d)
			}
		}
		if p.AccountID != nil && *p.AccountID != rule.AccountID {
			accountID = *p.AccountID
			if err := transactions.CheckAccount(ctx, q, householdID, accountID, fields); err != nil {
				return err
			}
		}
		if len(fields) > 0 {
			return httpx.ValidationError{Message: "some fields are not valid", Fields: fields}
		}

		txnID, err = addEntry(ctx, q, householdID, rule, id, entryParams{
			amountCents: amount,
			occurredOn:  occurredOn,
			accountID:   accountID,
			createdBy:   uuid.NullUUID{UUID: userID, Valid: true},
		})
		return err
	})
	if err != nil {
		return transactions.Transaction{}, err
	}
	return s.txns.Get(ctx, householdID, txnID)
}

// Skip marks a pending occurrence skipped, adding nothing. It is a conflict
// when the occurrence is no longer pending.
func (s *Service) Skip(ctx context.Context, householdID, id uuid.UUID) error {
	_, err := resolve(ctx, s.q, householdID, id, store.OccurrenceStatusSkipped)
	return err
}

// resolve moves a pending occurrence to status, or says why it cannot.
func resolve(ctx context.Context, q *store.Queries, householdID, id uuid.UUID, status store.OccurrenceStatus) (store.ResolvePendingOccurrenceRow, error) {
	occ, err := q.ResolvePendingOccurrence(ctx, store.ResolvePendingOccurrenceParams{ID: id, HouseholdID: householdID, Status: status})
	if err == nil {
		return occ, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return occ, fmt.Errorf("resolving occurrence: %w", err)
	}
	if _, err := q.GetOccurrenceStatus(ctx, store.GetOccurrenceStatusParams{ID: id, HouseholdID: householdID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return occ, errOccurrenceNotFound
		}
		return occ, fmt.Errorf("loading occurrence: %w", err)
	}
	return occ, errNotPending
}

// entryParams is what may differ from the rule in an added entry.
type entryParams struct {
	amountCents int64
	occurredOn  pgtype.Date
	accountID   uuid.UUID
	createdBy   uuid.NullUUID
}

// addEntry adds the entry for occurrence occID of rule and marks the
// occurrence confirmed with it. The description is the rule's name and the
// sign comes from the subcategory's kind. Run it inside a transaction.
func addEntry(ctx context.Context, q *store.Queries, householdID uuid.UUID, rule store.GetRecurringRuleRow, occID uuid.UUID, p entryParams) (uuid.UUID, error) {
	txnID, err := q.CreateTransaction(ctx, store.CreateTransactionParams{
		HouseholdID:           householdID,
		OccurredOn:            p.occurredOn,
		AmountCents:           transactions.Signed(rule.CategoryKind, false, p.amountCents),
		CategoryID:            rule.CategoryID,
		AccountID:             p.accountID,
		Description:           rule.Name,
		CreatedBy:             p.createdBy,
		RecurringOccurrenceID: uuid.NullUUID{UUID: occID, Valid: true},
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("creating recurring transaction: %w", err)
	}
	if _, err := q.SetOccurrenceTransaction(ctx, store.SetOccurrenceTransactionParams{
		ID:            occID,
		HouseholdID:   householdID,
		TransactionID: uuid.NullUUID{UUID: txnID, Valid: true},
	}); err != nil {
		return uuid.Nil, fmt.Errorf("confirming occurrence: %w", err)
	}
	return txnID, nil
}

// insertOccurrence adds an occurrence and reports whether it is new: false
// when the rule already has one on that date.
func insertOccurrence(ctx context.Context, q *store.Queries, householdID, ruleID uuid.UUID, due time.Time, status store.OccurrenceStatus) (uuid.NullUUID, error) {
	id, err := q.InsertOccurrence(ctx, store.InsertOccurrenceParams{
		HouseholdID: householdID,
		RuleID:      ruleID,
		DueOn:       pgDate(due),
		Status:      status,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return uuid.NullUUID{}, nil
	case err != nil:
		return uuid.NullUUID{}, fmt.Errorf("inserting occurrence: %w", err)
	}
	return uuid.NullUUID{UUID: id, Valid: true}, nil
}

// GenerateDue adds the occurrences due through today for every rule in the
// household that is not paused, and the entries of auto rules. Each rule
// runs in its own database transaction; a rule that fails is reported in
// the returned error and the others still run. It returns how many occurrences
// it added.
func (s *Service) GenerateDue(ctx context.Context, householdID uuid.UUID, today time.Time) (int, error) {
	ids, err := s.q.ListRuleIDsToGenerate(ctx, store.ListRuleIDsToGenerateParams{HouseholdID: householdID, Today: pgDate(today)})
	if err != nil {
		return 0, fmt.Errorf("listing rules to generate: %w", err)
	}
	total := 0
	var errs []error
	for _, id := range ids {
		var n int
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			var err error
			n, err = s.generateRule(ctx, store.New(tx), householdID, id, today, MaxCatchUp)
			return err
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("rule %s: %w", id, err))
			continue
		}
		total += n
	}
	return total, errors.Join(errs...)
}

// generateRule adds up to limit occurrences of one rule due through today,
// oldest first, from the day after its latest occurrence (or its start).
// It locks the rule first and does nothing for a rule that is gone or
// paused. Run it inside a transaction: an auto rule's occurrence and its
// entry are added together or not at all.
func (s *Service) generateRule(ctx context.Context, q *store.Queries, householdID, id uuid.UUID, today time.Time, limit int) (int, error) {
	r, err := q.GetRecurringRuleForUpdate(ctx, store.GetRecurringRuleForUpdateParams{ID: id, HouseholdID: householdID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("loading recurring rule: %w", err)
	case r.PausedAt != nil:
		return 0, nil
	}
	rule := store.GetRecurringRuleRow(r)
	last, err := lastDue(ctx, q, householdID, id)
	if err != nil {
		return 0, err
	}

	added := 0
	for _, due := range scheduleOf(rule).DueDates(nextFrom(rule, last), today, limit) {
		occID, err := insertOccurrence(ctx, q, householdID, id, due, store.OccurrenceStatusPending)
		if err != nil {
			return added, err
		}
		if !occID.Valid {
			continue
		}
		added++
		if rule.Mode != store.RecurringModeAuto {
			continue
		}
		if _, err := addEntry(ctx, q, householdID, rule, occID.UUID, entryParams{
			amountCents: rule.AmountCents,
			occurredOn:  pgDate(due),
			accountID:   rule.AccountID,
		}); err != nil {
			return added, err
		}
	}
	return added, nil
}

// RunGenerator runs GenerateDue for every household with an active rule
// now and then every interval until ctx is done. A household that fails is
// logged and the others still run.
func (s *Service) RunGenerator(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		s.generateAll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) generateAll(ctx context.Context) {
	households, err := s.q.ListHouseholdsWithActiveRules(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.ErrorContext(ctx, "recurring generation: listing households failed", "err", err)
		}
		return
	}
	today := clock.Today(s.clock)
	for _, h := range households {
		n, err := s.GenerateDue(ctx, h, today)
		switch {
		case err != nil && ctx.Err() == nil:
			slog.ErrorContext(ctx, "recurring generation failed", "household_id", h, "err", err)
		case n > 0:
			slog.InfoContext(ctx, "added recurring occurrences", "household_id", h, "count", n)
		}
	}
}
