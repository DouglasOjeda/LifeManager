import { useState, type ReactNode } from "react";
import { formatDollars } from "@/lib/money";
import type { PlanCategory } from "../api";
import {
  collapsedText,
  draftHasInvalid,
  entryCents,
  monthNames,
  sameEveryMonth,
  toEntry,
  type Draft,
  type Entry,
} from "../planMath";
import { PlanAmountField } from "./PlanAmountField";
import { usePlanRowSave } from "./usePlanRowSave";

export interface PlanRowProps {
  year: number;
  category: PlanCategory;
  draft: Draft | undefined;
  /** Typing: the row's new draft. */
  onDraft: (categoryId: string, draft: Draft) => void;
  /** After a save (or a blur with nothing changed): drop `sent` if still current. */
  onSaved: (categoryId: string, sent: Draft | undefined) => void;
  /** Viewers see amounts as text. */
  readOnly: boolean;
  /** Small text under the name, like a yearly item's parent. */
  detail?: string;
}

/**
 * A monthly subcategory: one field for every month, or "Vary by month"
 * for 12. Saves on blur, with every_month from the one field and months
 * from the 12.
 */
export function MonthlyRow(props: PlanRowProps) {
  const { year, category, draft, onDraft, onSaved, readOnly } = props;
  const row = usePlanRowSave(year, category.id, onSaved);
  const [expanded, setExpanded] = useState(false);

  const entries: Entry[] =
    draft && "months" in draft ? draft.months : category.months.map(toEntry);
  const months = entries.map(entryCents);
  const same = sameEveryMonth(months);

  if (readOnly || category.archived) {
    return (
      <StaticRow
        {...props}
        amount={collapsedText(category.months)}
        onClear={
          !readOnly && category.months.some((m) => m > 0)
            ? () => row.save({ every_month: 0 }, undefined)
            : undefined
        }
        error={row.error}
        months={category.same_every_month ? undefined : category.months}
      />
    );
  }

  const edit = (next: Entry[]) => {
    row.clearError();
    onDraft(category.id, { months: next });
  };

  const commit = (shape: "every_month" | "months") => {
    if (!draft || !("months" in draft) || draftHasInvalid(draft)) return;
    const values = draft.months.map(entryCents);
    if (values.every((v, i) => v === category.months[i])) {
      onSaved(category.id, draft);
      return;
    }
    row.save(
      shape === "every_month"
        ? { every_month: values[0] ?? 0 }
        : { months: values },
      draft,
    );
  };

  const invalid = entries.includes("invalid");

  return (
    <RowFrame
      {...props}
      saved={row.saved}
      error={row.error}
      link={
        <LinkButton
          disabled={expanded && invalid}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? "Done" : same ? "Vary by month" : "Edit months"}
        </LinkButton>
      }
      amount={
        same && !expanded ? (
          <PlanAmountField
            label={category.name}
            hideLabel
            entry={entries[0] ?? null}
            onEntry={(e) => edit(entries.map(() => e))}
            onCommit={() => commit("every_month")}
          />
        ) : (
          <button
            type="button"
            onClick={() => setExpanded(!expanded)}
            aria-expanded={expanded}
            className="min-h-11 w-full rounded-lg px-1 text-right text-sm text-slate-700 tabular-nums hover:bg-slate-50"
          >
            {collapsedText(months)}
          </button>
        )
      }
    >
      {expanded && (
        <div className="mt-2 grid grid-cols-3 gap-2 sm:grid-cols-4 md:grid-cols-6">
          {monthNames.map((name, i) => (
            <PlanAmountField
              key={name}
              label={name}
              entry={entries[i] ?? null}
              onEntry={(e) =>
                edit(entries.map((old, j) => (j === i ? e : old)))
              }
              onCommit={() => commit("months")}
            />
          ))}
        </div>
      )}
    </RowFrame>
  );
}

/** A yearly subcategory: one amount for the whole year. */
export function YearlyRow(props: PlanRowProps) {
  const { year, category, draft, onDraft, onSaved, readOnly } = props;
  const row = usePlanRowSave(year, category.id, onSaved);
  const savedCents = category.yearly_cents ?? 0;
  const entry = draft && "yearly" in draft ? draft.yearly : toEntry(savedCents);

  if (readOnly || category.archived) {
    return (
      <StaticRow
        {...props}
        amount={`${formatDollars(savedCents)}/yr`}
        onClear={
          !readOnly && savedCents > 0
            ? () => row.save({ yearly: 0 }, undefined)
            : undefined
        }
        error={row.error}
      />
    );
  }

  const commit = () => {
    if (!draft || !("yearly" in draft) || draftHasInvalid(draft)) return;
    const cents = entryCents(draft.yearly);
    if (cents === savedCents) {
      onSaved(category.id, draft);
      return;
    }
    row.save({ yearly: cents }, draft);
  };

  return (
    <RowFrame
      {...props}
      saved={row.saved}
      error={row.error}
      amount={
        <div className="flex items-center gap-1">
          <div className="min-w-0 flex-1">
            <PlanAmountField
              label={`${category.name} per year`}
              hideLabel
              entry={entry}
              onEntry={(e) => {
                row.clearError();
                onDraft(category.id, { yearly: e });
              }}
              onCommit={commit}
            />
          </div>
          <span aria-hidden="true" className="text-sm text-slate-500">
            /yr
          </span>
        </div>
      }
    />
  );
}

/**
 * A row as text: for viewers, and for archived subcategories that still
 * have an amount this year (which can only be cleared).
 */
function StaticRow({
  category,
  detail,
  amount,
  months,
  onClear,
  error,
}: PlanRowProps & {
  amount: string;
  /** The 12 months, when they differ, to show on request. */
  months?: number[];
  onClear?: () => void;
  error: string | null;
}) {
  const [expanded, setExpanded] = useState(false);
  return (
    <RowFrame
      category={category}
      detail={detail}
      saved={false}
      error={error}
      link={
        <>
          {months && (
            <LinkButton onClick={() => setExpanded(!expanded)}>
              {expanded ? "Hide months" : "Show months"}
            </LinkButton>
          )}
          {onClear && <LinkButton onClick={onClear}>Clear amount</LinkButton>}
        </>
      }
      amount={
        <p className="text-right text-slate-800 tabular-nums">{amount}</p>
      }
    >
      {expanded && months && (
        <dl className="mt-2 grid grid-cols-3 gap-x-4 gap-y-1 text-sm sm:grid-cols-4 md:grid-cols-6">
          {monthNames.map((name, i) => (
            <div key={name} className="flex justify-between gap-2">
              <dt className="text-slate-500">{name}</dt>
              <dd className="text-slate-800 tabular-nums">
                {formatDollars(months[i] ?? 0)}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </RowFrame>
  );
}

/** The row layout: name and links on the left, the amount on the right. */
function RowFrame({
  category,
  detail,
  saved,
  error,
  link,
  amount,
  children,
}: {
  category: PlanCategory;
  detail?: string;
  saved: boolean;
  error: string | null;
  link?: ReactNode;
  amount: ReactNode;
  children?: ReactNode;
}) {
  return (
    <li role="group" aria-label={category.name} className="px-4 py-2">
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <p className="flex min-w-0 items-center gap-2 text-slate-800">
            <span className="truncate">{category.name}</span>
            {category.archived && (
              <span className="shrink-0 rounded-full bg-slate-100 px-2 py-0.5 text-xs font-medium text-slate-600">
                Archived
              </span>
            )}
          </p>
          {detail && <p className="text-sm text-slate-500">{detail}</p>}
          {link && <div className="-ml-2 flex flex-wrap">{link}</div>}
        </div>
        <span className="flex w-5 shrink-0 justify-center">
          {saved && <SavedMark />}
        </span>
        <div className="w-36 shrink-0">{amount}</div>
      </div>
      {children}
      {error && (
        <p role="alert" className="mt-1 text-sm text-red-700">
          {error}
        </p>
      )}
    </li>
  );
}

function LinkButton({
  onClick,
  disabled,
  children,
}: {
  onClick: () => void;
  disabled?: boolean;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className="inline-flex min-h-11 items-center rounded-lg px-2 text-sm font-medium text-teal-700 hover:bg-teal-50 disabled:text-slate-400 disabled:hover:bg-transparent"
    >
      {children}
    </button>
  );
}

function SavedMark() {
  return (
    <svg
      role="img"
      aria-label="Saved"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={2.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      className="size-4 text-teal-600"
    >
      <path d="m5 12 5 5L20 7" />
    </svg>
  );
}
