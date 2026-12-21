import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { Link, useParams } from "react-router";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { currentMonth } from "@/lib/dates";
import { formatDollars } from "@/lib/money";
import {
  useYearOverview,
  type MonthState,
  type YearAmounts,
  type YearOverview,
  type YearParent,
  type YearYearlyItem,
} from "./api";
import { FIRST_YEAR, LAST_YEAR, budgetPaths, parseBudgetYear } from "./month";
import { useYearHasPlan } from "./usePlanned";
import {
  cellState,
  monthStates,
  resultFinished,
  resultTone,
  shortMonth,
  type ResultTone,
} from "./yearMath";

const cardClass = "rounded-2xl border border-slate-200 bg-white";

function thisYear(): number {
  return Number(currentMonth().slice(0, 4));
}

/** The year in the URL, or this year on the phone's calendar. */
function useYearParam(): number | null {
  const { year } = useParams();
  return year === undefined ? thisYear() : parseBudgetYear(year);
}

/**
 * The year view (DESIGN.md screen 7, /budget/year/:year): parents by month,
 * actual against planned, with the result and discounts under them and the
 * yearly items below. Every month cell opens that month's screen.
 */
export function YearPage() {
  const year = useYearParam();
  if (year === null) {
    return (
      <EmptyState
        title="That is not a year we can show"
        message={`Years go from ${FIRST_YEAR} to ${LAST_YEAR}.`}
        action={
          <Link
            to={budgetPaths.year(thisYear())}
            className="font-medium text-teal-700"
          >
            Go to this year
          </Link>
        }
      />
    );
  }
  // A new year starts scrolled to its own month, nothing expanded.
  return <YearView key={year} year={year} />;
}

function YearView({ year }: { year: number }) {
  const overview = useYearOverview(year);
  const hasPlan = useYearHasPlan(year);

  return (
    <div className="flex flex-col gap-4">
      <YearSwitcher year={year} />
      {(overview.isPending || hasPlan === undefined) && !overview.isError && (
        <Spinner label="Loading year" />
      )}
      {overview.isError && (
        <ErrorBanner
          error={overview.error}
          onRetry={() => void overview.refetch()}
        />
      )}
      {overview.data && hasPlan !== undefined && (
        <>
          <YearTable y={overview.data} hasPlan={hasPlan} />
          {overview.data.yearly_items.length > 0 && (
            <YearlyItemsCard y={overview.data} hasPlan={hasPlan} />
          )}
        </>
      )}
    </div>
  );
}

const arrowClass =
  "flex size-11 items-center justify-center rounded-full text-2xl text-slate-600 hover:bg-slate-100";
const offClass =
  "flex size-11 items-center justify-center text-2xl text-slate-300";

/** ‹ 2026 ›. Tapping the year jumps back to this year. */
function YearSwitcher({ year }: { year: number }) {
  const now = thisYear();
  return (
    <div className="flex items-center justify-between">
      {year > FIRST_YEAR ? (
        <Link
          to={budgetPaths.year(year - 1)}
          aria-label="Previous year"
          className={arrowClass}
        >
          ‹
        </Link>
      ) : (
        <span aria-hidden="true" className={offClass}>
          ‹
        </span>
      )}
      <h2 className="text-lg font-semibold text-slate-900">
        {year === now ? (
          year
        ) : (
          <Link
            to={budgetPaths.year(now)}
            title="Back to this year"
            className="inline-flex min-h-11 items-center rounded-lg px-3 hover:bg-slate-100"
          >
            {year}
            <span className="sr-only">, back to this year</span>
          </Link>
        )}
      </h2>
      {year < LAST_YEAR ? (
        <Link
          to={budgetPaths.year(year + 1)}
          aria-label="Next year"
          className={arrowClass}
        >
          ›
        </Link>
      ) : (
        <span aria-hidden="true" className={offClass}>
          ›
        </span>
      )}
    </div>
  );
}

/** What every row of the table needs to know about the year. */
interface TableContext {
  y: YearOverview;
  hasPlan: boolean;
  states: MonthState[];
  /** states, true where the month is still to come. */
  future: boolean[];
}

// The pinned first column: sticky, opaque, above the cells that scroll
// under it.
const pinnedClass =
  "sticky left-0 z-10 w-36 min-w-36 max-w-36 border-r border-r-slate-200 bg-white text-left";
/** The line above a row; `divider` is the one above the totals. */
const borderClass = (divider = false) =>
  divider ? "border-t-2 border-t-slate-300" : "border-t border-t-slate-100";
/** A month or total cell. */
const cellClass = (divider = false) =>
  `${borderClass(divider)} p-0 text-right align-top`;
/** A row's name in the pinned column. */
const headClass = (divider = false) => `${borderClass(divider)} align-middle`;
const currentClass = "bg-teal-50";

function YearTable({ y, hasPlan }: { y: YearOverview; hasPlan: boolean }) {
  const states = monthStates(y.year, y.current_month_index, thisYear());
  const ctx: TableContext = {
    y,
    hasPlan,
    states,
    future: states.map((s) => s === "future"),
  };
  const scroller = useRef<HTMLDivElement>(null);
  const current = useRef<HTMLTableCellElement>(null);

  // On load, scroll so this month is in view with the months before it,
  // and the column after it (next month, or Total in December).
  useLayoutEffect(() => {
    const box = scroller.current;
    const th = current.current;
    if (!box || !th) return;
    const next = th.nextElementSibling;
    const right =
      next instanceof HTMLElement
        ? next.offsetLeft + next.offsetWidth
        : th.offsetLeft + th.offsetWidth;
    box.scrollLeft = Math.max(0, right - box.clientWidth);
  }, []);

  return (
    <div
      ref={scroller}
      className={`${cardClass} isolate overflow-x-auto overscroll-x-contain`}
    >
      <table className="border-separate border-spacing-0 text-sm tabular-nums">
        <caption className="sr-only">
          {y.year} by month: actual spending with planned below
        </caption>
        <thead>
          <tr>
            <th
              scope="col"
              className={`${pinnedClass} z-20 px-3 py-2 font-medium text-slate-500`}
            >
              Category
            </th>
            {y.months.map((month, m) => (
              <th
                key={month}
                ref={m === y.current_month_index ? current : undefined}
                scope="col"
                aria-current={m === y.current_month_index ? "date" : undefined}
                className={`min-w-20 px-2 py-2 text-right font-medium ${
                  m === y.current_month_index
                    ? `${currentClass} text-teal-800`
                    : "text-slate-500"
                }`}
              >
                {shortMonth(m)}
              </th>
            ))}
            <th
              scope="col"
              className="min-w-24 border-l border-l-slate-200 px-3 py-2 text-right font-semibold text-slate-700"
            >
              Total
            </th>
          </tr>
        </thead>
        <tbody>
          {y.parents.map((p) => (
            <ParentRows key={p.id} p={p} ctx={ctx} />
          ))}
        </tbody>
        <tbody>
          <AmountsRow
            name="Spending"
            amounts={y.spending}
            ctx={ctx}
            to={(month) => budgetPaths.month(month)}
            strong
            divider
          />
          <AmountsRow
            name="Income"
            amounts={y.income}
            ctx={ctx}
            to={(month) => budgetPaths.income(month)}
            income
          />
          {/* With no plan there is nothing to be under or over. */}
          {hasPlan && <ResultRow ctx={ctx} />}
          <DiscountsRow ctx={ctx} />
        </tbody>
      </table>
    </div>
  );
}

function ParentRows({ p, ctx }: { p: YearParent; ctx: TableContext }) {
  const [open, setOpen] = useState(false);
  const expandable = p.categories.length > 0;

  return (
    <>
      <tr>
        <th scope="row" className={`${pinnedClass} ${headClass()} font-medium`}>
          {expandable ? (
            <button
              type="button"
              aria-expanded={open}
              onClick={() => setOpen((o) => !o)}
              className="flex min-h-11 w-full items-center gap-1 px-3 text-left text-slate-900 hover:bg-slate-50"
            >
              <span
                aria-hidden="true"
                className={`text-slate-400 transition-transform ${open ? "rotate-90" : ""}`}
              >
                ›
              </span>
              <span className="truncate">{p.name}</span>
            </button>
          ) : (
            <span className="flex min-h-11 items-center px-3 pl-7 text-slate-900">
              {p.name}
            </span>
          )}
        </th>
        <MonthCells
          name={p.name}
          amounts={p}
          ctx={ctx}
          to={(month) => budgetPaths.parent(p.id, month)}
        />
      </tr>
      {open &&
        p.categories.map((c) => (
          <tr key={c.id}>
            <th
              scope="row"
              className={`${pinnedClass} ${headClass()} bg-slate-50 py-2 pr-3 pl-7 font-normal text-slate-700`}
            >
              <span className="line-clamp-2">
                {c.name}
                {c.archived && (
                  <span className="text-xs text-slate-400"> (archived)</span>
                )}
              </span>
            </th>
            <MonthCells
              name={c.name}
              amounts={c}
              ctx={ctx}
              to={(month) => budgetPaths.category(p.id, c.id, month)}
              muted
            />
          </tr>
        ))}
    </>
  );
}

/** A labelled row of month cells, for Spending and Income. */
function AmountsRow({
  name,
  amounts,
  ctx,
  to,
  strong = false,
  income = false,
  divider = false,
}: {
  name: string;
  amounts: YearAmounts;
  ctx: TableContext;
  to: (month: string) => string;
  strong?: boolean;
  income?: boolean;
  divider?: boolean;
}) {
  return (
    <tr>
      <RowHeader strong={strong} divider={divider}>
        {name}
      </RowHeader>
      <MonthCells
        name={name}
        amounts={amounts}
        ctx={ctx}
        to={to}
        income={income}
        divider={divider}
      />
    </tr>
  );
}

function RowHeader({
  children,
  strong = false,
  divider = false,
}: {
  children: ReactNode;
  strong?: boolean;
  divider?: boolean;
}) {
  return (
    <th
      scope="row"
      className={`${pinnedClass} ${headClass(divider)} px-3 py-2 ${strong ? "font-semibold text-slate-900" : "font-medium text-slate-800"}`}
    >
      {children}
    </th>
  );
}

/**
 * The 12 month cells of a row plus its Total. Each month links to `to`;
 * empty months are a plain dash. Income is never "over": more is better.
 */
function MonthCells({
  name,
  amounts,
  ctx,
  to,
  muted = false,
  income = false,
  divider = false,
}: {
  name: string;
  amounts: YearAmounts;
  ctx: TableContext;
  to: (month: string) => string;
  muted?: boolean;
  income?: boolean;
  divider?: boolean;
}) {
  const { y, hasPlan, future } = ctx;
  return (
    <>
      {y.months.map((month, m) => (
        <td
          key={month}
          className={`${cellClass(divider)} ${m === y.current_month_index ? currentClass : muted ? "bg-slate-50" : ""}`}
        >
          <AmountCell
            label={`${name}, ${shortMonth(m)}`}
            actual={amounts.actual_cents[m] ?? 0}
            planned={amounts.planned_cents[m] ?? 0}
            future={future[m] ?? false}
            hasPlan={hasPlan}
            income={income}
            to={to(month)}
          />
        </td>
      ))}
      <td
        className={`${cellClass(divider)} border-l border-l-slate-200 ${muted ? "bg-slate-50" : ""}`}
      >
        <AmountCell
          label={`${name}, year total`}
          actual={amounts.total_actual_cents}
          planned={amounts.total_planned_cents}
          future={false}
          hasPlan={hasPlan}
          income={income}
          strong
        />
      </td>
    </>
  );
}

const cellBody = "flex min-h-11 flex-col justify-center px-2 py-1.5";

function AmountCell({
  label,
  actual,
  planned,
  future,
  hasPlan,
  income = false,
  strong = false,
  to,
}: {
  label: string;
  actual: number;
  planned: number;
  future: boolean;
  hasPlan: boolean;
  income?: boolean;
  strong?: boolean;
  to?: string;
}) {
  const state = cellState(actual, planned, future, hasPlan && !income);
  if (
    state === "empty" ||
    (state === "future" && (!hasPlan || planned === 0))
  ) {
    return (
      <span className={`${cellBody} text-slate-300`}>
        <span aria-hidden="true">–</span>
        <span className="sr-only">{label}: nothing</span>
      </span>
    );
  }

  let content: ReactNode;
  let spoken: string;
  if (state === "future") {
    content = (
      <span className="text-xs text-slate-400">{formatDollars(planned)}</span>
    );
    spoken = `${label}: ${formatDollars(planned)} planned`;
  } else {
    content = (
      <>
        <span
          className={`${state === "over" ? "font-medium text-red-700" : "text-slate-900"} ${strong ? "font-semibold" : ""}`}
        >
          {formatDollars(actual)}
        </span>
        {hasPlan && (
          <span className="text-xs text-slate-500">
            {formatDollars(planned)}
          </span>
        )}
      </>
    );
    spoken = hasPlan
      ? `${label}: ${formatDollars(actual)} of ${formatDollars(planned)}${state === "over" ? ", over plan" : ""}`
      : `${label}: ${formatDollars(actual)}`;
  }

  if (!to) {
    return (
      <span className={cellBody}>
        <span aria-hidden="true" className="flex flex-col">
          {content}
        </span>
        <span className="sr-only">{spoken}</span>
      </span>
    );
  }
  return (
    <Link
      to={to}
      aria-label={spoken}
      className={`${cellBody} hover:bg-slate-100`}
    >
      {content}
    </Link>
  );
}

const resultClass: Record<ResultTone, string> = {
  future: "text-slate-300",
  left: "text-slate-800",
  under: "text-teal-700",
  over: "text-red-700",
  even: "text-slate-800",
};

const resultWord: Record<ResultTone, string> = {
  future: "",
  left: "left",
  under: "under",
  over: "over",
  even: "on plan",
};

/**
 * Under or over plan for each finished month, green or red; this month is
 * what is left. The total counts finished months only.
 */
function ResultRow({ ctx }: { ctx: TableContext }) {
  const { y, states } = ctx;
  const total = resultFinished(y.result_cents, states);
  const allFinished = states.every((s) => s === "past");
  return (
    <tr>
      <RowHeader>Result</RowHeader>
      {y.months.map((month, m) => (
        <td
          key={month}
          className={`${cellClass()} ${m === y.current_month_index ? currentClass : ""}`}
        >
          <ResultCell
            label={`Result, ${shortMonth(m)}`}
            cents={y.result_cents[m] ?? 0}
            tone={resultTone(y.result_cents[m] ?? 0, states[m] ?? "future")}
          />
        </td>
      ))}
      <td className={`${cellClass()} border-l border-l-slate-200`}>
        <ResultCell
          label={allFinished ? "Result, year total" : "Result, finished months"}
          cents={total ?? 0}
          tone={total === null ? "future" : resultTone(total, "past")}
          strong
        />
      </td>
    </tr>
  );
}

function ResultCell({
  label,
  cents,
  tone,
  strong = false,
}: {
  label: string;
  cents: number;
  tone: ResultTone;
  strong?: boolean;
}) {
  if (tone === "future") {
    return (
      <span className={`${cellBody} ${resultClass.future}`}>
        <span aria-hidden="true">–</span>
        <span className="sr-only">{label}: not yet</span>
      </span>
    );
  }
  const amount = formatDollars(Math.abs(cents));
  return (
    <span className={`${cellBody} ${resultClass[tone]}`}>
      <span aria-hidden="true" className="flex flex-col">
        <span className={strong ? "font-semibold" : "font-medium"}>
          {amount}
        </span>
        <span className="text-xs">{resultWord[tone]}</span>
      </span>
      <span className="sr-only">
        {label}: {amount} {resultWord[tone]}
      </span>
    </span>
  );
}

function DiscountsRow({ ctx }: { ctx: TableContext }) {
  const { y } = ctx;
  return (
    <tr>
      <RowHeader>Discounts saved</RowHeader>
      {y.months.map((month, m) => {
        const saved = y.discounts_saved_cents[m] ?? 0;
        return (
          <td
            key={month}
            className={`${cellClass()} ${m === y.current_month_index ? currentClass : ""}`}
          >
            {saved === 0 ? (
              <span className={`${cellBody} text-slate-300`}>
                <span aria-hidden="true">–</span>
                <span className="sr-only">
                  Discounts saved, {shortMonth(m)}: nothing
                </span>
              </span>
            ) : (
              <Link
                to={budgetPaths.discounts(month)}
                aria-label={`Discounts saved, ${shortMonth(m)}: ${formatDollars(saved)}`}
                className={`${cellBody} text-teal-700 hover:bg-slate-100`}
              >
                {formatDollars(saved)}
              </Link>
            )}
          </td>
        );
      })}
      <td className={`${cellClass()} border-l border-l-slate-200`}>
        <span className={`${cellBody} font-semibold text-teal-700`}>
          {formatDollars(y.total_discounts_saved_cents)}
        </span>
      </td>
    </tr>
  );
}

/**
 * Yearly items, apart from the table as on the month screen: paid this
 * year against the year's plan, and the months they were paid in.
 */
function YearlyItemsCard({
  y,
  hasPlan,
}: {
  y: YearOverview;
  hasPlan: boolean;
}) {
  const headingId = useId();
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
        {y.yearly_items.map((item) => (
          <li key={item.id} className="px-4 py-3">
            <YearlyItemRow item={item} months={y.months} hasPlan={hasPlan} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function YearlyItemRow({
  item,
  months,
  hasPlan,
}: {
  item: YearYearlyItem;
  months: string[];
  hasPlan: boolean;
}) {
  const over = hasPlan && item.over;
  const paid = months.flatMap((month, m) => {
    const cents = item.actual_cents[m] ?? 0;
    return cents === 0 ? [] : [{ month, m, cents }];
  });
  return (
    <>
      <div className="flex items-baseline justify-between gap-3">
        <span>
          <span className="font-medium text-slate-900">{item.name}</span>
          <span className="block text-sm text-slate-500">
            {item.parent_name}
          </span>
        </span>
        <span className="text-right tabular-nums">
          <span
            className={`font-semibold ${over ? "text-red-700" : "text-slate-900"}`}
          >
            {formatDollars(item.total_actual_cents)}
          </span>
          {hasPlan && (
            <span className="text-slate-500">
              {" "}
              of {formatDollars(item.planned_year_cents)}
            </span>
          )}
          <span className="block text-sm text-slate-500">
            {over ? "over plan this year" : "this year"}
          </span>
        </span>
      </div>
      {paid.length === 0 ? (
        <p className="mt-1 text-sm text-slate-500">Nothing paid yet.</p>
      ) : (
        <ul
          aria-label={`${item.name} by month`}
          className="mt-2 flex flex-wrap gap-2"
        >
          {paid.map(({ month, m, cents }) => (
            <li key={month}>
              <Link
                to={budgetPaths.category(item.parent_id, item.id, month)}
                className="inline-flex min-h-9 items-center rounded-full border border-slate-200 px-3 text-sm text-slate-700 tabular-nums hover:bg-slate-50"
              >
                {shortMonth(m)} {formatDollars(cents)}
              </Link>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
