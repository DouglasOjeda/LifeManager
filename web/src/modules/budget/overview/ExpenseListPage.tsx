import { useEffect, useRef } from "react";
import { Link, useParams } from "react-router";
import { useCategoryTree } from "@/core/categories/api";
import { BackLink } from "@/core/ui/BackLink";
import { Button } from "@/core/ui/Button";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { currentMonth, formatMonth } from "@/lib/dates";
import { formatCents, formatDollars } from "@/lib/money";
import {
  useTransactions,
  type Transaction,
  type TransactionFilters,
} from "../transactions/api";
import { budgetPaths, useMonthParam } from "./month";
import { entryTitle, groupByDay } from "./overviewMath";

/** /budget/c/:parentId/:categoryId: one subcategory's entries for a month. */
export function CategoryExpensesPage() {
  const month = useMonthParam() ?? currentMonth();
  const { parentId = "", categoryId = "" } = useParams();
  const names = useTreeNames(parentId, categoryId);
  return (
    <ExpenseList
      month={month}
      filters={{ month, category_id: categoryId }}
      back={{
        to: budgetPaths.parent(parentId, month),
        label: names.parent ?? "Back",
      }}
      title={names.category ?? "Expenses"}
      total="spent"
      emptyTitle="Nothing logged here this month"
      showCategory={false}
    />
  );
}

/** /budget/c/:parentId/all: every entry under a parent for a month. */
export function ParentExpensesPage() {
  const month = useMonthParam() ?? currentMonth();
  const { parentId = "" } = useParams();
  const names = useTreeNames(parentId);
  return (
    <ExpenseList
      month={month}
      // Yearly items are not part of the parent's total or counts, so they
      // stay out of its list too.
      filters={{ month, parent_id: parentId, plan_period: "monthly" }}
      back={{
        to: budgetPaths.parent(parentId, month),
        label: names.parent ?? "Back",
      }}
      title={names.parent ? `All ${names.parent} expenses` : "All expenses"}
      total="spent"
      emptyTitle="Nothing logged here this month"
      showCategory
    />
  );
}

/** /budget/discounts: the month's entries that had an original price. */
export function DiscountsPage() {
  const month = useMonthParam() ?? currentMonth();
  return (
    <ExpenseList
      month={month}
      filters={{ month, discounted: true }}
      back={{ to: budgetPaths.month(month), label: formatMonth(month) }}
      title="Discounts saved"
      total="saved"
      emptyTitle="No discounts this month"
      showCategory
    />
  );
}

/**
 * /budget/income: the month's income entries. Income has no parent screen;
 * the month's Income line links here.
 */
export function IncomePage() {
  const month = useMonthParam() ?? currentMonth();
  return (
    <ExpenseList
      month={month}
      filters={{ month, kind: "income" }}
      back={{ to: budgetPaths.month(month), label: formatMonth(month) }}
      title="Income"
      total="spent"
      emptyTitle="No income logged this month"
      emptyMessage="Tap + to add income."
      showCategory
    />
  );
}

/** Parent and subcategory names from the tree, archived ones included. */
function useTreeNames(
  parentId: string,
  categoryId?: string,
): { parent?: string; category?: string } {
  const tree = useCategoryTree({ includeArchived: true });
  const parent = tree.data?.find((p) => p.id === parentId);
  const category = parent?.children.find((c) => c.id === categoryId);
  return { parent: parent?.name, category: category?.name };
}

interface ExpenseListProps {
  month: string;
  filters: TransactionFilters;
  back: { to: string; label: string };
  title: string;
  /** What the header total adds up: spending, or discounts saved. */
  total: "spent" | "saved";
  emptyTitle: string;
  emptyMessage?: string;
  /** Name the subcategory on rows, for lists that span several. */
  showCategory: boolean;
}

/**
 * DESIGN.md screen 3: entries newest first, grouped by day, with the total
 * at the top. More load as the end of the list scrolls into view.
 */
function ExpenseList({
  month,
  filters,
  back,
  title,
  total,
  emptyTitle,
  emptyMessage = "Tap + to add an expense.",
  showCategory,
}: ExpenseListProps) {
  const list = useTransactions(filters);
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const first = list.data?.pages[0];
  const groups = groupByDay(items);

  return (
    <div className="flex flex-col gap-4">
      <BackLink to={back.to} label={back.label} />

      <header className="flex items-end justify-between gap-3 px-1">
        <div className="min-w-0">
          <h2 className="truncate text-lg font-semibold text-slate-900">
            {title}
          </h2>
          <p className="text-sm text-slate-500">{formatMonth(month)}</p>
        </div>
        {first && (
          <p className="shrink-0 text-right tabular-nums">
            <span className="block text-xs text-slate-500">
              {total === "saved" ? "Saved" : "Total"}
            </span>
            <span className="text-lg font-semibold text-slate-900">
              {formatDollars(
                total === "saved"
                  ? first.total_discount_cents
                  : first.total_display_cents,
              )}
            </span>
          </p>
        )}
      </header>

      {list.isPending && <Spinner label="Loading entries" />}
      {list.isError && (
        <ErrorBanner error={list.error} onRetry={() => void list.refetch()} />
      )}
      {list.isSuccess && items.length === 0 && (
        <EmptyState title={emptyTitle} message={emptyMessage} />
      )}

      {groups.map((group) => (
        <section key={group.date} aria-label={group.label}>
          <h3 className="px-1 pb-1 text-sm font-semibold text-slate-500">
            {group.label}
          </h3>
          <ul className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white">
            {group.items.map((tx) => (
              <li key={tx.id}>
                <EntryRow tx={tx} showCategory={showCategory} />
              </li>
            ))}
          </ul>
        </section>
      ))}

      {list.hasNextPage && (
        <LoadMore
          loading={list.isFetchingNextPage}
          onLoad={() => {
            if (!list.isFetchingNextPage) void list.fetchNextPage();
          }}
        />
      )}
    </div>
  );
}

/**
 * Loads the next page when it scrolls into view (infinite scroll). It is
 * also a button, for a tap or where IntersectionObserver is missing.
 */
function LoadMore({
  loading,
  onLoad,
}: {
  loading: boolean;
  onLoad: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const onLoadRef = useRef(onLoad);
  useEffect(() => {
    onLoadRef.current = onLoad;
  });
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) onLoadRef.current();
      },
      { rootMargin: "400px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return (
    <div ref={ref} className="flex flex-col">
      <Button variant="secondary" disabled={loading} onClick={onLoad}>
        {loading ? "Loading…" : "Load more"}
      </Button>
    </div>
  );
}

function EntryRow({
  tx,
  showCategory,
}: {
  tx: Transaction;
  showCategory: boolean;
}) {
  const sign = tx.is_refund ? "-" : tx.kind === "income" ? "+" : "";
  const detail = [
    // The title is already the subcategory when there is no description.
    showCategory && tx.description ? tx.category.name : null,
    tx.account.name,
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <Link
      to={budgetPaths.expense(tx.id)}
      className="flex min-h-14 items-center justify-between gap-3 px-4 py-2 hover:bg-slate-50"
    >
      <span className="flex min-w-0 flex-col">
        <span className="truncate font-medium text-slate-900">
          {entryTitle(tx)}
        </span>
        <span className="truncate text-xs text-slate-500">{detail}</span>
      </span>
      <span className="flex shrink-0 flex-col items-end">
        <span
          className={`font-medium tabular-nums ${
            tx.is_refund || tx.kind === "income"
              ? "text-teal-700"
              : "text-slate-900"
          }`}
        >
          {sign}
          {formatCents(tx.display_cents)}
        </span>
        {tx.is_refund && (
          <span className="text-xs font-medium text-teal-700">Refund</span>
        )}
      </span>
    </Link>
  );
}
