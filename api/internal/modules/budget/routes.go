// Package budget is the budget module: expenses and income, the yearly
// plan, the month overview, and later the year view and recurring
// expenses. It may import core and platform, never another module.
package budget

import (
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DouglasOjeda/LifeManager/api/internal/core/auth"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/overview"
	"github.com/DouglasOjeda/LifeManager/api/internal/modules/budget/plan"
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
	r := chi.NewRouter()
	r.Use(auth.RequireAuth)
	r.Mount("/transactions", transactions.Routes(transactions.NewService(d.Queries, d.Clock)))
	r.Mount("/plans", plan.Routes(plan.NewService(d.Pool)))
	r.Mount("/months", overview.Routes(overview.NewService(d.Queries, d.Clock)))
	return r
}
