import { Link, useParams } from "react-router";
import { BackLink } from "@/core/ui/BackLink";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { currentMonth, formatMonth, parseMonth } from "@/lib/dates";
import { formatDollars } from "@/lib/money";
import { useMonthOverview, type MonthParent } from "./api";
import { BarRow } from "./components/BarRow";
import { ProgressBar } from "./components/ProgressBar";
import { budgetPaths, useMonthParam } from "./month";
import { barPercent, parentCount } from "./overviewMath";
import { useYearHasPlan } from "./usePlanned";

/**
 * One parent for a month (DESIGN.md screen 2): its total, each
 * subcategory with its bar and count, and a link to all its expenses.
 */
export function ParentPage() {
  const month = useMonthParam() ?? currentMonth();
  const { parentId = "" } = useParams();
  const overview = useMonthOverview(month);
  const hasPlan = useYearHasPlan(parseMonth(month)?.year ?? 0);
  const parent = overview.data?.parents.find((p) => p.id === parentId);

  return (
    <div className="flex flex-col gap-4">
      <BackLink to={budgetPaths.month(month)} label={formatMonth(month)} />
      {(overview.isPending || hasPlan === undefined) && !overview.isError && (
        <Spinner label="Loading" />
      )}
      {overview.isError && (
        <ErrorBanner
          error={overview.error}
          onRetry={() => void overview.refetch()}
        />
      )}
      {overview.data && hasPlan !== undefined && !parent && (
        <EmptyState
          title="Category not found"
          message="It is not one of the budget's spending categories."
        />
      )}
      {parent && hasPlan !== undefined && (
        <ParentBody parent={parent} month={month} hasPlan={hasPlan} />
      )}
    </div>
  );
}

function ParentBody({
  parent,
  month,
  hasPlan,
}: {
  parent: MonthParent;
  month: string;
  hasPlan: boolean;
}) {
  const count = parentCount(parent);
  const largest = Math.max(1, ...parent.categories.map((c) => c.actual_cents));

  return (
    <>
      <section className="rounded-2xl border border-slate-200 bg-white px-4 py-3">
        <h2 className="text-lg font-semibold text-slate-900">
          {parent.name}
          <span className="font-normal text-slate-500">
            {" "}
            · {formatMonth(month)}
          </span>
        </h2>
        <p className="mt-1 tabular-nums">
          <span
            className={`text-lg font-semibold ${hasPlan && parent.over ? "text-red-700" : "text-slate-900"}`}
          >
            {formatDollars(parent.actual_cents)}
          </span>
          {hasPlan && (
            <span className="text-slate-500">
              {" "}
              of {formatDollars(parent.planned_cents)}
            </span>
          )}
        </p>
        {hasPlan && (
          <ProgressBar
            percent={barPercent(parent.actual_cents, parent.planned_cents)}
            over={parent.over}
            className="mt-2"
          />
        )}
      </section>

      <section
        aria-label="Subcategories"
        className="overflow-hidden rounded-2xl border border-slate-200 bg-white"
      >
        {parent.categories.length === 0 ? (
          <p className="px-4 py-3 text-sm text-slate-500">
            No monthly subcategories. Add some in Settings › Categories.
          </p>
        ) : (
          <ul className="divide-y divide-slate-100">
            {parent.categories.map((c) => (
              <li key={c.id}>
                <BarRow
                  to={budgetPaths.category(parent.id, c.id, month)}
                  name={c.archived ? `${c.name} (archived)` : c.name}
                  detail={
                    c.count === 0
                      ? "No expenses"
                      : `${c.count} ${c.count === 1 ? "expense" : "expenses"}`
                  }
                  actualCents={c.actual_cents}
                  plannedCents={hasPlan ? c.planned_cents : undefined}
                  percent={
                    hasPlan
                      ? barPercent(c.actual_cents, c.planned_cents)
                      : barPercent(c.actual_cents, largest)
                  }
                  over={hasPlan && c.over}
                  muted={c.empty}
                />
              </li>
            ))}
          </ul>
        )}
        <Link
          to={budgetPaths.allInParent(parent.id, month)}
          className="flex min-h-12 items-center justify-between gap-3 border-t border-slate-100 px-4 font-medium text-teal-700 hover:bg-teal-50"
        >
          All {parent.name} expenses ({count})<span aria-hidden="true">›</span>
        </Link>
      </section>
    </>
  );
}
