import { useId, useMemo, useState } from "react";
import { Link, useLocation, useNavigate, useSearchParams } from "react-router";
import { usePermissions } from "@/core/auth/usePermissions";
import { useCategoryTree } from "@/core/categories/api";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { addMonths, currentMonth, parseMonth } from "@/lib/dates";
import { formatDollars } from "@/lib/money";
import { PendingSheet } from "../recurring/components/PendingSheet";
import {
  useMonthOverview,
  usePrefetchNeighbours,
  type MonthOverview,
  type MonthParent,
  type YearlyItem,
} from "./api";
import { BarRow } from "./components/BarRow";
import { MonthSwitcher } from "./components/MonthSwitcher";
import { ProgressBar } from "./components/ProgressBar";
import {
  PENDING_PARAM,
  budgetPaths,
  isBudgetMonth,
  useMonthParam,
} from "./month";
import {
  barPercent,
  percentText,
  planWarningText,
  resultLine,
  type Tone,
} from "./overviewMath";
import { useSwipe } from "./swipe";
import { useYearHasPlan } from "./usePlanned";

const cardClass = "rounded-2xl border border-slate-200 bg-white";

/**
 * The budget home (DESIGN.md screen 1): one month against the plan, from
 * ?month=YYYY-MM or this month. Arrows or a sideways swipe change months.
 */
export function MonthPage() {
  const month = useMonthParam();
  if (month === null) {
    return (
      <EmptyState
        title="That is not a month we can show"
        message="Months go from January 2000 to December 2100."
        action={
          <Link
            to={budgetPaths.month(currentMonth())}
            className="font-medium text-teal-700"
          >
            Go to this month
          </Link>
        }
      />
    );
  }
  return (
    <>
      <MonthView month={month} />
      {/* Outside the swipe area: touches in a sheet bubble to its parent. */}
      <PendingRecurring month={month} />
    </>
  );
}

function MonthView({ month }: { month: string }) {
  const navigate = useNavigate();
  const overview = useMonthOverview(month);
  const year = parseMonth(month)?.year ?? 0;
  const hasPlan = useYearHasPlan(year);
  usePrefetchNeighbours(month, overview.isSuccess);

  const swipe = useSwipe((direction) => {
    const to = addMonths(month, direction === "next" ? 1 : -1);
    if (isBudgetMonth(to)) void navigate(budgetPaths.month(to));
  });

  return (
    // pan-y: the browser keeps vertical scrolling, sideways moves are ours.
    <div {...swipe} className="flex touch-pan-y flex-col gap-4">
      <MonthSwitcher month={month} />
      {(overview.isPending || hasPlan === undefined) && !overview.isError && (
        <Spinner label="Loading month" />
      )}
      {overview.isError && (
        <ErrorBanner
          error={overview.error}
          onRetry={() => void overview.refetch()}
        />
      )}
      {overview.data && hasPlan !== undefined && (
        <MonthBody m={overview.data} year={year} hasPlan={hasPlan} />
      )}
    </div>
  );
}

/**
 * The recurring items to confirm, open while the URL has ?confirm=recurring
 * (the month screen's "N recurring to confirm" link).
 */
function PendingRecurring({ month }: { month: string }) {
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const navigate = useNavigate();
  if (params.get(PENDING_PARAM) !== "recurring") return null;

  const close = () => {
    // Opened from the link: Back to the month. Opened from a shared URL
    // or a reload: drop the param.
    if (isFromMonthLink(location.state)) {
      void navigate(-1);
      return;
    }
    setParams(
      (p) => {
        p.delete(PENDING_PARAM);
        return p;
      },
      { replace: true },
    );
  };
  return <PendingSheet month={month} onClose={close} />;
}

const fromMonthLink = { pendingFromMonth: true };

function isFromMonthLink(state: unknown): boolean {
  return (
    typeof state === "object" &&
    state !== null &&
    "pendingFromMonth" in state &&
    state.pendingFromMonth === true
  );
}

function MonthBody({
  m,
  year,
  hasPlan,
}: {
  m: MonthOverview;
  year: number;
  hasPlan: boolean;
}) {
  const { canWrite } = usePermissions();
  return (
    <>
      {!hasPlan && canWrite && (
        <Link
          to={budgetPaths.plan(year)}
          className={`${cardClass} flex min-h-14 items-center justify-between gap-3 px-4 py-3 font-medium text-teal-700 hover:bg-teal-50`}
        >
          Set up your {year} plan
          <span aria-hidden="true">›</span>
        </Link>
      )}
      <SummaryCard m={m} hasPlan={hasPlan} />
      <ParentList m={m} hasPlan={hasPlan} />
      {m.yearly_items.length > 0 && (
        <YearlyItemsCard
          items={m.yearly_items}
          month={m.month}
          hasPlan={hasPlan}
        />
      )}
      {m.pending_recurring_count > 0 && (
        <Link
          to={budgetPaths.pendingRecurring(m.month)}
          state={fromMonthLink}
          className={`${cardClass} flex min-h-14 items-center justify-between gap-3 px-4 py-3 font-medium text-slate-800 hover:bg-slate-50`}
        >
          {m.pending_recurring_count} recurring to confirm
          <span aria-hidden="true" className="text-teal-700">
            ›
          </span>
        </Link>
      )}
      <nav aria-label="Budget pages" className="flex gap-2">
        <Link
          to={budgetPaths.plan(year)}
          className="inline-flex min-h-11 items-center rounded-lg px-2 font-medium text-teal-700 hover:bg-teal-50"
        >
          Plan
        </Link>
        <Link
          to={budgetPaths.year(year)}
          className="inline-flex min-h-11 items-center rounded-lg px-2 font-medium text-teal-700 hover:bg-teal-50"
        >
          Year view
        </Link>
      </nav>
    </>
  );
}

const toneClass: Record<Tone, string> = {
  neutral: "text-slate-800",
  good: "text-teal-700",
  bad: "text-red-700",
};

function SummaryCard({ m, hasPlan }: { m: MonthOverview; hasPlan: boolean }) {
  const spent = m.spending;
  const percent = percentText(spent.actual_cents, spent.planned_cents);
  const result = resultLine(m);
  const over = spent.actual_cents > spent.planned_cents;

  return (
    <section aria-label="Summary" className={`${cardClass} px-4 py-3`}>
      <AmountLine
        label="Spent"
        actual={spent.actual_cents}
        planned={hasPlan ? spent.planned_cents : undefined}
      />
      {hasPlan && (
        <div className="mt-2 flex items-center gap-3">
          <ProgressBar
            percent={barPercent(spent.actual_cents, spent.planned_cents)}
            over={over}
            className="flex-1"
          />
          {percent && (
            <span className="w-11 shrink-0 text-right text-sm text-slate-500 tabular-nums">
              {percent}
            </span>
          )}
        </div>
      )}
      {/* Income has no parent screen: the line opens the income list. */}
      <Link
        to={budgetPaths.income(m.month)}
        className="-mx-2 mt-1 block rounded-lg px-2 py-1 hover:bg-slate-50"
      >
        <AmountLine
          label="Income"
          actual={m.income.actual_cents}
          planned={hasPlan ? m.income.planned_cents : undefined}
          chevron
        />
      </Link>
      {hasPlan && (
        <div className="mt-3">
          <p className={`font-medium ${toneClass[result.tone]}`}>
            {result.text}
          </p>
          {result.hint && (
            <p className="text-sm text-slate-500">{result.hint}</p>
          )}
        </div>
      )}
      {hasPlan && m.plan_warning && (
        <p className="mt-2 rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-800">
          {planWarningText(m.plan_warning.spending_over_income_cents)}
        </p>
      )}
      {m.discounts.saved_cents > 0 && (
        <Link
          to={budgetPaths.discounts(m.month)}
          className="-mx-2 mt-2 flex min-h-11 items-center justify-between gap-3 rounded-lg px-2 text-sm text-slate-700 hover:bg-slate-50"
        >
          <span>Discounts saved this month</span>
          <span className="font-medium text-teal-700 tabular-nums">
            {formatDollars(m.discounts.saved_cents)}
            <span aria-hidden="true"> ›</span>
          </span>
        </Link>
      )}
    </section>
  );
}

function AmountLine({
  label,
  actual,
  planned,
  chevron = false,
  className = "",
}: {
  label: string;
  actual: number;
  planned?: number;
  /** A › after the amounts, for a line that is a link. */
  chevron?: boolean;
  className?: string;
}) {
  return (
    <span
      className={`flex items-baseline justify-between gap-3 text-slate-800 ${className}`}
    >
      <span>{label}</span>
      <span className="tabular-nums">
        <span className="text-lg font-semibold text-slate-900">
          {formatDollars(actual)}
        </span>
        {planned !== undefined && (
          <span className="text-slate-500"> of {formatDollars(planned)}</span>
        )}
        {chevron && (
          <span aria-hidden="true" className="text-teal-700">
            {" "}
            ›
          </span>
        )}
      </span>
    </span>
  );
}

function ParentList({ m, hasPlan }: { m: MonthOverview; hasPlan: boolean }) {
  const [showAll, setShowAll] = useState(false);
  const shown = showAll ? m.parents : m.parents.filter((p) => !p.empty);
  const hidden = m.parents.length - m.parents.filter((p) => !p.empty).length;
  // With no plan, bars compare parents with each other instead.
  const largest = Math.max(1, ...m.parents.map((p) => p.actual_cents));

  return (
    <section aria-label="Categories" className={`${cardClass} overflow-hidden`}>
      {shown.length === 0 && (
        <p className="px-4 py-3 text-sm text-slate-500">
          Nothing planned or spent this month.
        </p>
      )}
      {shown.length > 0 && (
        <ul className="divide-y divide-slate-100">
          {shown.map((p) => (
            <li key={p.id}>
              <ParentRow
                p={p}
                month={m.month}
                hasPlan={hasPlan}
                largest={largest}
              />
            </li>
          ))}
        </ul>
      )}
      {hidden > 0 && (
        <button
          type="button"
          aria-expanded={showAll}
          onClick={() => setShowAll((s) => !s)}
          className="flex min-h-12 w-full items-center border-t border-slate-100 px-4 text-left text-sm font-medium text-teal-700 hover:bg-teal-50"
        >
          {showAll ? "Hide empty categories" : "Show all categories"}
        </button>
      )}
    </section>
  );
}

function ParentRow({
  p,
  month,
  hasPlan,
  largest,
}: {
  p: MonthParent;
  month: string;
  hasPlan: boolean;
  largest: number;
}) {
  return (
    <BarRow
      to={budgetPaths.parent(p.id, month)}
      name={p.name}
      actualCents={p.actual_cents}
      plannedCents={hasPlan ? p.planned_cents : undefined}
      percent={
        hasPlan
          ? barPercent(p.actual_cents, p.planned_cents)
          : barPercent(p.actual_cents, largest)
      }
      over={hasPlan && p.over}
      muted={p.empty}
    />
  );
}

function YearlyItemsCard({
  items,
  month,
  hasPlan,
}: {
  items: YearlyItem[];
  month: string;
  hasPlan: boolean;
}) {
  const headingId = useId();
  // Yearly items carry no parent id; the tree has it, for the links.
  const tree = useCategoryTree({ includeArchived: true });
  const parentOf = useMemo(() => {
    const map = new Map<string, string>();
    for (const parent of tree.data ?? []) {
      for (const child of parent.children) map.set(child.id, parent.id);
    }
    return map;
  }, [tree.data]);

  return (
    <section
      aria-labelledby={headingId}
      className={`${cardClass} overflow-hidden`}
    >
      <h3
        id={headingId}
        className="border-b border-slate-100 bg-slate-50 px-4 py-3 font-semibold text-slate-900"
      >
        Yearly items
      </h3>
      <ul className="divide-y divide-slate-100">
        {items.map((item) => {
          const parentId = parentOf.get(item.id);
          return (
            <li key={item.id}>
              <BarRow
                to={
                  parentId
                    ? budgetPaths.category(parentId, item.id, month)
                    : undefined
                }
                name={item.name}
                detail={
                  item.actual_this_month_cents !== 0
                    ? `${item.parent_name} · ${formatDollars(item.actual_this_month_cents)} this month`
                    : item.parent_name
                }
                actualCents={item.actual_year_to_date_cents}
                plannedCents={hasPlan ? item.planned_year_cents : undefined}
                suffix="this year"
                percent={barPercent(
                  item.actual_year_to_date_cents,
                  hasPlan
                    ? item.planned_year_cents
                    : item.actual_year_to_date_cents,
                )}
                over={hasPlan && item.over}
              />
            </li>
          );
        })}
      </ul>
    </section>
  );
}
