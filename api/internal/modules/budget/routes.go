// Package budget is the budget module: expenses and income, the yearly
// plan, the month overview, recurring expenses and the year view.
// It may import core and platform, never another module.
package budget

import (
	"context"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/overview"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/plan"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/recurring"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/transactions"
	"github.com/DouglasOjeda/LifeManager/api/internal/platform/clock"
	"github.com/DouglasOjeda/LifeManager/api/internal/store"
)

// Deps is what the budget module needs from the server.
type Deps struct {
	// Pool is for packages whose writes run in a transaction.
	Pool    *pgxpool.Pool
	Queries *store.Queries
	// Clock says what "today" is, in APP_TIMEZONE.
	Clock clock.Clock
}

// Routes returns the module's routes, mounted at /api/v1/budget.
// auth.LoadSession must already run on the parent router. Every budget
// route needs a session; each package adds auth.CanWrite to its writes.
func Routes(d Deps) chi.Router {
	rec := recurring.NewService(d.Pool, d.Clock)
	r := chi.NewRouter()
	r.Use(auth.RequireAuth)
	r.Mount("/transactions", transactions.Routes(transactions.NewService(d.Queries, d.Clock)))
	r.Mount("/plans", plan.Routes(plan.NewService(d.Pool)))
	// The month and year screens add what is due first, so they are right
	// even when the hourly job has not run yet.
	ov := overview.NewService(d.Queries, d.Clock)
	r.With(rec.GenerateDueFirst).Mount("/months", overview.Routes(ov))
	r.With(rec.GenerateDueFirst).Mount("/years", overview.YearRoutes(ov))
	r.Mount("/recurring", recurring.Routes(rec))
	return r
}

// RecurringInterval is how often RunJobs generates recurring occurrences.
const RecurringInterval = time.Hour

// RunJobs runs the module's background work until ctx is done: today that
// is generating recurring occurrences for every household, now and every
// RecurringInterval. Start it in its own goroutine.
func RunJobs(ctx context.Context, d Deps) {
	recurring.NewService(d.Pool, d.Clock).RunGenerator(ctx, RecurringInterval)
}
