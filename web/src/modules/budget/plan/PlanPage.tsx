import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useMemo, useState, type ReactNode } from "react";
import { Link, useParams } from "react-router";
import { usePermissions } from "@/core/auth/usePermissions";
import { useCategoryTree, type ParentCategory } from "@/core/categories/api";
import { SubcategorySheet } from "@/core/categories/components/SubcategorySheet";
import { Button } from "@/core/ui/Button";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { currentMonth } from "@/lib/dates";
import { formatDollars } from "@/lib/money";
import {
  planKeys,
  useCopyPlan,
  usePlan,
  usePlanYears,
  type Plan,
  type PlanParent,
} from "./api";
import {
  MonthlyRow,
  YearlyRow,
  type PlanRowProps,
} from "./components/PlanRows";
import {
  liveTotals,
  monthsOverIncome,
  overIncomeText,
  perMonthText,
  type Draft,
  type Drafts,
  type LiveTotals,
} from "./planMath";

const MIN_YEAR = 2000;
const MAX_YEAR = 2100;

/** The year in the URL, or this year on the phone's calendar. */
function useYearParam(): number | null {
  const { year } = useParams();
  if (year === undefined) return Number(currentMonth().slice(0, 4));
  if (!/^\d{4}$/.test(year)) return null;
  const n = Number(year);
  return n >= MIN_YEAR && n <= MAX_YEAR ? n : null;
}

/**
 * Plan for one year (/budget/plan/:year): one amount per subcategory for
 * every month, or 12 when it varies; yearly items; planned income first.
 * Every field saves on blur, and totals follow what is typed.
 */
export function PlanPage() {
  const year = useYearParam();
  if (year === null) {
    return (
      <EmptyState
        title="That is not a plan year"
        message={`Plans go from ${MIN_YEAR} to ${MAX_YEAR}.`}
        action={
          <Link to="/budget/plan" className="font-medium text-teal-700">
            Go to this year's plan
          </Link>
        }
      />
    );
  }
  // A new year starts with no drafts and nothing expanded.
  return <PlanYear key={year} year={year} />;
}

function PlanYear({ year }: { year: number }) {
  const plan = usePlan(year);
  const years = usePlanYears();

  return (
    <div className="flex flex-col gap-4">
      <YearSwitcher year={year} />
      {(plan.isPending || years.isPending) && <Spinner label="Loading plan" />}
      {plan.isError && (
        <ErrorBanner error={plan.error} onRetry={() => void plan.refetch()} />
      )}
      {!plan.isError && years.isError && (
        <ErrorBanner error={years.error} onRetry={() => void years.refetch()} />
      )}
      {plan.data && years.data && (
        <PlanEditor plan={plan.data} planYears={years.data} />
      )}
    </div>
  );
}

function YearSwitcher({ year }: { year: number }) {
  const arrow =
    "flex size-11 items-center justify-center rounded-full text-2xl text-slate-600 hover:bg-slate-100";
  const off =
    "flex size-11 items-center justify-center text-2xl text-slate-300";
  return (
    <div className="flex items-center justify-between">
      {year > MIN_YEAR ? (
        <Link
          to={`/budget/plan/${year - 1}`}
          aria-label="Previous year"
          className={arrow}
        >
          ‹
        </Link>
      ) : (
        <span aria-hidden="true" className={off}>
          ‹
        </span>
      )}
      <h2 className="text-lg font-semibold text-slate-900">Plan {year}</h2>
      {year < MAX_YEAR ? (
        <Link
          to={`/budget/plan/${year + 1}`}
          aria-label="Next year"
          className={arrow}
        >
          ›
        </Link>
      ) : (
        <span aria-hidden="true" className={off}>
          ›
        </span>
      )}
    </div>
  );
}

function PlanEditor({ plan, planYears }: { plan: Plan; planYears: number[] }) {
  const { canWrite } = usePermissions();
  const queryClient = useQueryClient();
  const tree = useCategoryTree();
  const [drafts, setDrafts] = useState<Drafts>({});
  const [fromScratch, setFromScratch] = useState(false);
  const [adding, setAdding] = useState<ParentCategory | null>(null);

  const totals = useMemo(() => liveTotals(plan, drafts), [plan, drafts]);

  const onDraft = useCallback(
    (id: string, draft: Draft) => setDrafts((d) => ({ ...d, [id]: draft })),
    [],
  );
  const onSaved = useCallback(
    (id: string, sent: Draft | undefined) =>
      setDrafts((d) => {
        if (d[id] !== sent) return d;
        const next = { ...d };
        delete next[id];
        return next;
      }),
    [],
  );

  const empty = !planYears.includes(plan.year);
  // The latest earlier year with a plan, normally last year.
  const copyFrom = planYears.filter((y) => y < plan.year).at(-1);

  if (empty && !canWrite) {
    return (
      <EmptyState
        title={`No plan for ${plan.year} yet`}
        message="Nothing is planned for this year."
      />
    );
  }
  if (empty && copyFrom !== undefined && !fromScratch) {
    return (
      <EmptyYearCard
        year={plan.year}
        copyFrom={copyFrom}
        onScratch={() => setFromScratch(true)}
      />
    );
  }

  const rowProps = (
    category: PlanRowProps["category"],
    detail?: string,
  ): PlanRowProps => ({
    year: plan.year,
    category,
    draft: drafts[category.id],
    onDraft,
    onSaved,
    readOnly: !canWrite,
    detail,
  });

  const income = plan.parents.filter((p) => p.kind === "income");
  const expense = plan.parents.filter((p) => p.kind === "expense");
  const yearlyItems = expense.flatMap((p) =>
    p.categories
      .filter((c) => c.plan_period === "yearly")
      .map((c) => ({ category: c, parent: p })),
  );
  const treeParent = (id: string) => tree.data?.find((p) => p.id === id);

  return (
    <>
      <TotalsCard totals={totals} />

      {[...income, ...expense].map((parent) => (
        <ParentSection
          key={parent.id}
          parent={parent}
          months={totals.parents[parent.id] ?? []}
          onAdd={
            canWrite && treeParent(parent.id)
              ? () => setAdding(treeParent(parent.id) ?? null)
              : undefined
          }
        >
          {parent.categories
            .filter(
              (c) => parent.kind === "income" || c.plan_period === "monthly",
            )
            .map((c) =>
              c.plan_period === "yearly" ? (
                <YearlyRow key={c.id} {...rowProps(c)} />
              ) : (
                <MonthlyRow key={c.id} {...rowProps(c)} />
              ),
            )}
        </ParentSection>
      ))}

      <section
        aria-label="Yearly items"
        className="overflow-hidden rounded-2xl border border-slate-200 bg-white"
      >
        <SectionHeader
          name="Yearly items"
          total={`${formatDollars(totals.yearlyItems)}/yr`}
        />
        {yearlyItems.length === 0 ? (
          <p className="px-4 py-3 text-sm text-slate-500">
            None yet. Turn on "Plan this yearly" for a subcategory, like car
            insurance, to plan it here.
          </p>
        ) : (
          <ul className="divide-y divide-slate-100">
            {yearlyItems.map(({ category, parent }) => (
              <YearlyRow
                key={category.id}
                {...rowProps(category, parent.name)}
              />
            ))}
          </ul>
        )}
      </section>

      {adding && (
        <SubcategorySheet
          parent={adding}
          subcategory={null}
          parents={tree.data ?? []}
          onClose={() => {
            setAdding(null);
            // The plan lists subcategories too; show the new one.
            void queryClient.invalidateQueries({
              queryKey: planKeys.year(plan.year),
            });
          }}
        />
      )}
    </>
  );
}

function TotalsCard({ totals }: { totals: LiveTotals }) {
  const over = monthsOverIncome(totals);
  return (
    <section
      aria-label="Totals"
      className="rounded-2xl border border-slate-200 bg-white px-4 py-3"
    >
      <p className="text-slate-800 tabular-nums">
        Planned spending{" "}
        <span className="font-semibold">
          {perMonthText(totals.expenseMonthly)}
        </span>{" "}
        · Income{" "}
        <span className="font-semibold">
          {perMonthText(totals.incomeMonthly)}
        </span>
      </p>
      {totals.yearlyIncome > 0 && (
        <p className="text-sm text-slate-500 tabular-nums">
          Plus yearly income {formatDollars(totals.yearlyIncome)}/yr
        </p>
      )}
      {totals.yearlyItems > 0 && (
        <p className="text-sm text-slate-500 tabular-nums">
          Plus yearly items {formatDollars(totals.yearlyItems)}/yr
        </p>
      )}
      {over > 0 && (
        <p className="mt-1 text-sm font-medium text-red-700">
          {overIncomeText(over)}
        </p>
      )}
    </section>
  );
}

function EmptyYearCard({
  year,
  copyFrom,
  onScratch,
}: {
  year: number;
  copyFrom: number;
  onScratch: () => void;
}) {
  const copy = useCopyPlan(year);
  return (
    <section className="flex flex-col gap-3 rounded-2xl border border-slate-200 bg-white p-6">
      <h3 className="text-lg font-semibold text-slate-900">
        {year} has no plan yet
      </h3>
      <p className="text-slate-600">
        Start with every amount from {copyFrom} and adjust what changed, or
        start with an empty plan.
      </p>
      <Button disabled={copy.isPending} onClick={() => copy.mutate(copyFrom)}>
        {copy.isPending ? "Copying…" : `Copy plan from ${copyFrom}`}
      </Button>
      <Button variant="secondary" disabled={copy.isPending} onClick={onScratch}>
        Start from scratch
      </Button>
      {copy.isError && <ErrorBanner error={copy.error} />}
    </section>
  );
}

function ParentSection({
  parent,
  months,
  onAdd,
  children,
}: {
  parent: PlanParent;
  months: number[];
  onAdd?: () => void;
  children: ReactNode[];
}) {
  return (
    <section
      aria-label={parent.name}
      className="overflow-hidden rounded-2xl border border-slate-200 bg-white"
    >
      <SectionHeader name={parent.name} total={perMonthText(months)} />
      {children.length === 0 ? (
        <p className="px-4 py-3 text-sm text-slate-500">
          {parent.categories.length === 0
            ? "No subcategories yet."
            : "All planned yearly, under Yearly items."}
        </p>
      ) : (
        <ul className="divide-y divide-slate-100">{children}</ul>
      )}
      {onAdd && (
        <button
          type="button"
          onClick={onAdd}
          aria-label={`Add subcategory to ${parent.name}`}
          className="flex min-h-12 w-full items-center gap-2 border-t border-slate-100 px-4 text-left font-medium text-teal-700 hover:bg-teal-50"
        >
          <span aria-hidden="true">+</span> Add subcategory
        </button>
      )}
    </section>
  );
}

function SectionHeader({ name, total }: { name: string; total: string }) {
  return (
    <h3 className="flex min-h-12 items-center justify-between gap-2 border-b border-slate-100 bg-slate-50 px-4 font-semibold text-slate-900">
      <span className="truncate">{name}</span>
      <span className="shrink-0 tabular-nums">{total}</span>
    </h3>
  );
}
