import { Link } from "react-router";
import { addMonths, currentMonth, formatMonth } from "@/lib/dates";
import { budgetPaths, isBudgetMonth } from "../month";

const arrowClass =
  "flex size-11 items-center justify-center rounded-full text-2xl text-slate-600 hover:bg-slate-100";
const offClass =
  "flex size-11 items-center justify-center text-2xl text-slate-300";

/**
 * ‹ December 2026 ›. The arrows go one month back or ahead; tapping the
 * month name jumps back to this month.
 */
export function MonthSwitcher({ month }: { month: string }) {
  const previous = addMonths(month, -1);
  const next = addMonths(month, 1);
  const thisMonth = currentMonth();

  return (
    <div className="flex items-center justify-between">
      {isBudgetMonth(previous) ? (
        <Link
          to={budgetPaths.month(previous)}
          aria-label="Previous month"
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
        {month === thisMonth ? (
          formatMonth(month)
        ) : (
          <Link
            to={budgetPaths.month(thisMonth)}
            title="Back to this month"
            className="inline-flex min-h-11 items-center rounded-lg px-3 hover:bg-slate-100"
          >
            {formatMonth(month)}
            <span className="sr-only">, back to this month</span>
          </Link>
        )}
      </h2>
      {isBudgetMonth(next) ? (
        <Link
          to={budgetPaths.month(next)}
          aria-label="Next month"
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
