import { useState, type ReactNode } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { ApiError } from "@/core/api/client";
import { usePermissions } from "@/core/auth/usePermissions";
import { BackLink } from "@/core/ui/BackLink";
import { Button } from "@/core/ui/Button";
import { ConfirmDialog } from "@/core/ui/ConfirmDialog";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { useCanGoBack } from "@/core/ui/historyContext";
import { Spinner } from "@/core/ui/Spinner";
import { useToast } from "@/core/ui/toastContext";
import { formatLongDate } from "@/lib/dates";
import { formatCents } from "@/lib/money";
import { budgetPaths } from "../overview/month";
import { RuleSheet } from "../recurring/components/RuleSheet";
import { valuesFromTransaction } from "../recurring/ruleForm";
import { useDeleteTransaction, useTransaction, type Transaction } from "./api";
import { useQuickAdd } from "./quickAddContext";

/**
 * Where an entry lives in the drill down: its subcategory's list for its
 * month. Income has no parent screen, so it goes to the month's income
 * list.
 */
function listPath(tx: Transaction): { to: string; label: string } {
  const month = tx.occurred_on.slice(0, 7);
  if (tx.kind === "income") {
    return { to: budgetPaths.income(month), label: "Income" };
  }
  return {
    to: budgetPaths.category(tx.category.parent_id, tx.category.id, month),
    label: tx.category.name,
  };
}

/** One expense or income entry (DESIGN.md screen 4), with Edit and Delete. */
export function ExpenseDetailPage() {
  const { id = "" } = useParams();
  const tx = useTransaction(id);

  const canGoBack = useCanGoBack();
  const back = tx.data ? listPath(tx.data) : { to: "/budget", label: "Budget" };

  return (
    <div className="flex flex-col gap-4">
      {/* Reached from a subcategory, a parent's list or discounts: go back
          to whichever it was. */}
      <BackLink to={back.to} label={canGoBack ? "Back" : back.label} history />
      {tx.isPending && <Spinner label="Loading" />}
      {tx.isError &&
        (tx.error instanceof ApiError && tx.error.status === 404 ? (
          <EmptyState
            title="Entry not found"
            message="It may have been deleted."
          />
        ) : (
          <ErrorBanner error={tx.error} onRetry={() => void tx.refetch()} />
        ))}
      {tx.data && <Detail tx={tx.data} />}
    </div>
  );
}

function Detail({ tx }: { tx: Transaction }) {
  const { canWrite } = usePermissions();
  const quickAdd = useQuickAdd();
  const remove = useDeleteTransaction();
  const navigate = useNavigate();
  const canGoBack = useCanGoBack();
  const toast = useToast();
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [makingRecurring, setMakingRecurring] = useState(false);
  const [deleteError, setDeleteError] = useState<unknown>(null);

  const doDelete = () => {
    setDeleteError(null);
    remove.mutate(tx.id, {
      onSuccess: () => {
        toast.show({ message: `Deleted ${formatCents(tx.display_cents)}` });
        // Back to the list it was opened from, or to its subcategory's.
        if (canGoBack) {
          void navigate(-1);
        } else {
          void navigate(listPath(tx).to, { replace: true });
        }
      },
      onError: (err) => {
        setConfirmDelete(false);
        setDeleteError(err);
      },
    });
  };

  const label = tx.is_refund
    ? "Refund"
    : tx.kind === "income"
      ? "Income"
      : null;

  return (
    <>
      <section className="flex flex-col items-center gap-1 py-4 text-center">
        {label && (
          <span className="rounded-full bg-teal-50 px-2.5 py-0.5 text-xs font-medium text-teal-800">
            {label}
          </span>
        )}
        <p className="text-4xl font-semibold text-slate-900 tabular-nums">
          {formatCents(tx.display_cents)}
        </p>
        <p
          className={
            tx.description ? "text-lg text-slate-800" : "text-lg text-slate-500"
          }
        >
          {tx.description || tx.category.name}
        </p>
      </section>

      <dl className="divide-y divide-slate-100 rounded-2xl border border-slate-200 bg-white">
        <Row label="Date">{formatLongDate(tx.occurred_on)}</Row>
        <Row label="Category">
          {tx.category.parent_name} › {tx.category.name}
        </Row>
        <Row label="Account">{tx.account.name}</Row>
        {tx.original_cents !== null && (
          <Row label="Original">
            {formatCents(tx.original_cents)}
            {tx.discount_cents !== null && (
              <span className="text-teal-700">
                {" "}
                (saved {formatCents(tx.discount_cents)})
              </span>
            )}
          </Row>
        )}
        <Row label="Notes">
          {tx.notes ? (
            <span className="whitespace-pre-wrap">{tx.notes}</span>
          ) : (
            <span className="text-slate-400">—</span>
          )}
        </Row>
        {tx.recurring && (
          <Row label="Recurring">
            <Link
              to={`/settings/recurring?rule=${encodeURIComponent(tx.recurring.rule_id)}`}
              className="font-medium text-teal-700"
            >
              {tx.recurring.name}
              <span aria-hidden="true"> ›</span>
            </Link>
          </Row>
        )}
      </dl>

      {deleteError !== null && <ErrorBanner error={deleteError} />}

      {canWrite && (
        <div className="grid grid-cols-2 gap-3">
          <Button
            variant="secondary"
            onClick={() => quickAdd.open({ transaction: tx })}
          >
            Edit
          </Button>
          <Button
            variant="dangerOutline"
            onClick={() => setConfirmDelete(true)}
          >
            Delete
          </Button>
          {/* A refund is a one off; an entry from a rule already repeats. */}
          {!tx.is_refund && !tx.recurring && (
            <Button
              variant="ghost"
              className="col-span-2"
              onClick={() => setMakingRecurring(true)}
            >
              Make recurring
            </Button>
          )}
        </div>
      )}

      {canWrite && makingRecurring && (
        <RuleSheet
          initialValues={valuesFromTransaction(tx)}
          onClose={() => setMakingRecurring(false)}
        />
      )}

      <ConfirmDialog
        open={confirmDelete}
        title={`Delete this ${tx.kind === "income" ? "income" : "expense"}?`}
        message={`${formatCents(tx.display_cents)} · ${tx.category.name} on ${formatLongDate(tx.occurred_on)}. This cannot be undone.`}
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={doDelete}
        onCancel={() => setConfirmDelete(false)}
      />
    </>
  );
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex min-h-12 items-baseline justify-between gap-4 px-4 py-3">
      <dt className="shrink-0 text-sm text-slate-500">{label}</dt>
      <dd className="min-w-0 text-right text-slate-900">{children}</dd>
    </div>
  );
}
