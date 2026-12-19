import { useState } from "react";
import { Link } from "react-router";
import { Button } from "@/core/ui/Button";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { currentMonth, formatShortDate } from "@/lib/dates";
import { formatCents } from "@/lib/money";
import { useTransactions, type Transaction } from "./api";

/**
 * Temporary: this month's entries, newest first, so quick add and the
 * detail screen can be tried end to end. 025 replaces it with drill down.
 */
export function ExpenseListPage() {
  const [month] = useState(() => currentMonth());
  const list = useTransactions({ month });
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="flex flex-col gap-4">
      <h2 className="px-1 text-sm font-semibold text-slate-500">This month</h2>

      {list.isPending && <Spinner label="Loading entries" />}
      {list.isError && (
        <ErrorBanner error={list.error} onRetry={() => void list.refetch()} />
      )}
      {list.isSuccess && items.length === 0 && (
        <EmptyState
          title="Nothing logged this month"
          message="Tap + to add an expense."
        />
      )}

      {items.length > 0 && (
        <ul className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white">
          {items.map((tx) => (
            <li key={tx.id}>
              <EntryRow tx={tx} />
            </li>
          ))}
        </ul>
      )}

      {list.hasNextPage && (
        <Button
          variant="secondary"
          disabled={list.isFetchingNextPage}
          onClick={() => void list.fetchNextPage()}
        >
          {list.isFetchingNextPage ? "Loading…" : "Load more"}
        </Button>
      )}
    </div>
  );
}

function EntryRow({ tx }: { tx: Transaction }) {
  const amount =
    tx.kind === "income"
      ? `+${formatCents(tx.display_cents)}`
      : formatCents(tx.display_cents);
  return (
    <Link
      to={`/budget/expenses/${encodeURIComponent(tx.id)}`}
      className="flex min-h-14 items-center justify-between gap-3 px-4 py-2 hover:bg-slate-50"
    >
      <span className="flex min-w-0 flex-col">
        <span className="truncate font-medium text-slate-900">
          {tx.description || tx.category.name}
        </span>
        <span className="truncate text-sm text-slate-500">
          {/* The title already names the subcategory when there is no description. */}
          {[
            formatShortDate(tx.occurred_on),
            tx.description ? tx.category.name : null,
            tx.account.name,
          ]
            .filter(Boolean)
            .join(" · ")}
        </span>
      </span>
      <span className="flex shrink-0 flex-col items-end">
        <span
          className={`font-medium tabular-nums ${
            tx.kind === "income" ? "text-teal-700" : "text-slate-900"
          }`}
        >
          {amount}
        </span>
        {tx.is_refund && (
          <span className="text-xs font-medium text-teal-700">Refund</span>
        )}
      </span>
    </Link>
  );
}
