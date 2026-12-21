import { useState } from "react";
import { useSearchParams } from "react-router";
import { usePermissions } from "@/core/auth/usePermissions";
import { BackLink } from "@/core/ui/BackLink";
import { Button } from "@/core/ui/Button";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { useCanGoBack } from "@/core/ui/historyContext";
import { Spinner } from "@/core/ui/Spinner";
import { formatShortDate, todayISO } from "@/lib/dates";
import { formatCents } from "@/lib/money";
import { useRecurringRules, type RecurringRule } from "./api";
import { RuleSheet } from "./components/RuleSheet";
import { scheduleText } from "./schedule";

/**
 * Settings → Recurring (DESIGN.md screen 8): every rule with its schedule
 * and mode. ?rule=<id> opens that rule, which is how an entry's
 * "Recurring" row links here.
 */
export function RecurringSettingsPage() {
  const { canWrite } = usePermissions();
  const rules = useRecurringRules();
  const canGoBack = useCanGoBack();
  const [params, setParams] = useSearchParams();
  // "new": adding, a rule id: editing it, null: closed.
  const [editing, setEditing] = useState<string | null>(null);

  const linked = params.get("rule");
  const openId = editing ?? (canWrite ? linked : null);
  const openRule =
    openId && openId !== "new"
      ? rules.data?.find((r) => r.id === openId)
      : undefined;

  const close = () => {
    setEditing(null);
    if (linked !== null) {
      setParams(
        (p) => {
          p.delete("rule");
          return p;
        },
        { replace: true },
      );
    }
  };

  return (
    <div className="flex flex-col gap-4">
      {/* Also reached from an entry's Recurring row: back to it. */}
      <BackLink
        to="/settings"
        label={canGoBack ? "Back" : "Settings"}
        history
      />

      {canWrite && (
        <div className="flex justify-end">
          <Button onClick={() => setEditing("new")}>Add recurring</Button>
        </div>
      )}

      {rules.isPending && <Spinner label="Loading recurring" />}
      {rules.isError && (
        <ErrorBanner error={rules.error} onRetry={() => void rules.refetch()} />
      )}
      {rules.data?.length === 0 && (
        <EmptyState
          title="Nothing recurring yet"
          message="Add rent, subscriptions and other bills that repeat. Or open an expense and tap Make recurring."
        />
      )}
      {rules.data && rules.data.length > 0 && (
        <ul
          aria-label="Recurring rules"
          className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white"
        >
          {rules.data.map((rule) => (
            <li key={rule.id}>
              <RuleRow
                rule={rule}
                highlighted={rule.id === linked}
                onEdit={canWrite ? () => setEditing(rule.id) : undefined}
              />
            </li>
          ))}
        </ul>
      )}

      {canWrite && openId === "new" && <RuleSheet onClose={close} />}
      {canWrite && openRule && (
        <RuleSheet key={openRule.id} rule={openRule} onClose={close} />
      )}
    </div>
  );
}

/** Paused, Ended, or nothing for a rule that is running. */
function ruleState(rule: RecurringRule, today: string): string | null {
  if (rule.paused) return "Paused";
  if (
    rule.next_due_on === null &&
    rule.ends_on !== null &&
    rule.ends_on < today
  ) {
    return "Ended";
  }
  return null;
}

function RuleRow({
  rule,
  highlighted,
  onEdit,
}: {
  rule: RecurringRule;
  highlighted: boolean;
  /** Missing for viewers: the row is then plain text. */
  onEdit?: () => void;
}) {
  const state = ruleState(rule, todayISO());
  const when = [
    scheduleText(rule),
    rule.next_due_on ? `next ${formatShortDate(rule.next_due_on)}` : null,
  ]
    .filter(Boolean)
    .join(" · ");

  const content = (
    <>
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="flex items-center gap-2">
          <span
            className={`truncate font-medium ${state ? "text-slate-500" : "text-slate-900"}`}
          >
            {rule.name}
          </span>
          <span
            className={`shrink-0 rounded-full px-2 py-0.5 text-xs font-medium ${
              rule.mode === "auto"
                ? "bg-teal-50 text-teal-800"
                : "bg-slate-100 text-slate-700"
            }`}
          >
            {rule.mode === "auto" ? "Auto" : "Confirm"}
          </span>
          {state && (
            <span className="shrink-0 rounded-full bg-amber-100 px-2 py-0.5 text-xs font-medium text-amber-800">
              {state}
            </span>
          )}
        </span>
        <span className="truncate text-sm text-slate-500">
          {rule.category.parent_name} › {rule.category.name} ·{" "}
          {rule.account.name}
        </span>
        <span className="text-sm text-slate-500">{when}</span>
      </span>
      <span
        className={`shrink-0 font-medium tabular-nums ${
          state ? "text-slate-500" : "text-slate-900"
        }`}
      >
        {rule.kind === "income" ? "+" : ""}
        {formatCents(rule.amount_cents)}
      </span>
    </>
  );
  const rowClass = `flex min-h-16 w-full items-start justify-between gap-3 px-4 py-3 text-left ${
    highlighted ? "bg-teal-50" : ""
  }`;

  if (!onEdit) return <div className={rowClass}>{content}</div>;
  return (
    <button
      type="button"
      onClick={onEdit}
      className={`${rowClass} hover:bg-slate-50`}
    >
      {content}
    </button>
  );
}
