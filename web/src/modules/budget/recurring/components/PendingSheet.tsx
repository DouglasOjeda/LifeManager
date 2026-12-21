import { useState } from "react";
import { useAccounts } from "@/core/accounts/api";
import { ApiError } from "@/core/api/client";
import { formErrors } from "@/core/api/errors";
import { usePermissions } from "@/core/auth/usePermissions";
import { Button } from "@/core/ui/Button";
import { DateField } from "@/core/ui/DateField";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { MoneyField } from "@/core/ui/MoneyField";
import { Select } from "@/core/ui/Select";
import { Sheet } from "@/core/ui/Sheet";
import { Spinner } from "@/core/ui/Spinner";
import { useToast } from "@/core/ui/toastContext";
import { formatLongDate } from "@/lib/dates";
import { formatCents } from "@/lib/money";
import {
  useConfirmOccurrence,
  usePendingRecurring,
  useSkipOccurrence,
  type ConfirmInput,
  type PendingOccurrence,
} from "../api";
import { pendingForMonth } from "../pending";

/**
 * "N recurring to confirm" from the month screen: each item with Confirm
 * (one tap), Edit (amount, date and account, then confirm) and Skip.
 * Viewers see the list only.
 */
export function PendingSheet({
  month,
  onClose,
}: {
  month: string;
  onClose: () => void;
}) {
  const pending = usePendingRecurring();
  const items = pending.data ? pendingForMonth(pending.data, month) : [];

  return (
    <Sheet open onClose={onClose} title="Recurring to confirm">
      {pending.isPending && <Spinner label="Loading" />}
      {pending.isError && (
        <ErrorBanner
          error={pending.error}
          onRetry={() => void pending.refetch()}
        />
      )}
      {pending.data && items.length === 0 && (
        <p className="py-6 text-center text-slate-600">
          All done. Nothing left to confirm.
        </p>
      )}
      {items.length > 0 && (
        <ul className="-mx-5 divide-y divide-slate-100">
          {items.map((item) => (
            <li key={item.id} className="px-5 py-3">
              <PendingItem item={item} />
            </li>
          ))}
        </ul>
      )}
    </Sheet>
  );
}

// The confirm body's fields, and what the edit form calls them.
const confirmFields = ["amount_cents", "occurred_on", "account_id"] as const;
const fieldLabels: Record<string, string> = {
  amount_cents: "Amount",
  occurred_on: "Date",
  account_id: "Account",
};

function PendingItem({ item }: { item: PendingOccurrence }) {
  const { canWrite } = usePermissions();
  const toast = useToast();
  const confirm = useConfirmOccurrence();
  const skip = useSkipOccurrence();
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState<unknown>(null);

  const busy = confirm.isPending || skip.isPending;

  const onFailed = (err: unknown) => {
    if (err instanceof ApiError && err.status === 409) {
      // Confirmed or skipped elsewhere; the refetch drops it.
      toast.show({ message: `${item.rule.name} was already handled` });
      return;
    }
    // A rejected edit names its field: "Date: must be at most 1 year in
    // the future".
    const { fields, general } = formErrors(err, confirmFields);
    setError(
      general ??
        Object.entries(fields)
          .map(([field, message]) => `${fieldLabels[field]}: ${message}`)
          .join(" "),
    );
  };

  // mutateAsync, not mutate with callbacks: confirming drops this row from
  // the list at once, and mutate's callbacks never run once the row is
  // gone. The toast lives in the layout, so it can show after the await.
  const doConfirm = async (changes: ConfirmInput = {}) => {
    setError(null);
    try {
      const tx = await confirm.mutateAsync({ id: item.id, ...changes });
      toast.show({
        message: `Confirmed ${item.rule.name} · ${formatCents(tx.display_cents)}`,
      });
    } catch (err) {
      onFailed(err);
    }
  };

  const doSkip = async () => {
    setError(null);
    try {
      await skip.mutateAsync(item.id);
      toast.show({
        message: `Skipped ${item.rule.name} for ${formatLongDate(item.due_on)}`,
      });
    } catch (err) {
      onFailed(err);
    }
  };

  return (
    <div className="flex flex-col gap-3">
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col">
          <span className="truncate font-medium text-slate-900">
            {item.rule.name}
          </span>
          <span className="text-sm text-slate-500">
            Due {formatLongDate(item.due_on)}
          </span>
          <span className="truncate text-sm text-slate-500">
            {item.category.parent_name} › {item.category.name} ·{" "}
            {item.account.name}
          </span>
        </div>
        <span className="shrink-0 font-semibold text-slate-900 tabular-nums">
          {formatCents(item.amount_cents)}
        </span>
      </div>

      {canWrite && !editing && (
        <div className="grid grid-cols-3 gap-2">
          <Button disabled={busy} onClick={() => void doConfirm()}>
            {confirm.isPending ? "Confirming…" : "Confirm"}
          </Button>
          <Button
            variant="secondary"
            disabled={busy}
            onClick={() => setEditing(true)}
          >
            Edit
          </Button>
          <Button variant="ghost" disabled={busy} onClick={() => void doSkip()}>
            {skip.isPending ? "Skipping…" : "Skip"}
          </Button>
        </div>
      )}
      {canWrite && editing && (
        <EditAndConfirm
          item={item}
          pending={confirm.isPending}
          onConfirm={(changes) => void doConfirm(changes)}
          onCancel={() => setEditing(false)}
        />
      )}
      {error !== null && <ErrorBanner error={error} />}
    </div>
  );
}

/** Amount, date and account to change before confirming. */
function EditAndConfirm({
  item,
  pending,
  onConfirm,
  onCancel,
}: {
  item: PendingOccurrence;
  pending: boolean;
  onConfirm: (changes: ConfirmInput) => void;
  onCancel: () => void;
}) {
  const accounts = useAccounts();
  const [amount, setAmount] = useState<number | null>(item.amount_cents);
  const [date, setDate] = useState(item.due_on);
  const [accountId, setAccountId] = useState(item.account.id);

  const options = (accounts.data ?? []).map((a) => ({
    value: a.id,
    label: a.name,
  }));
  if (!options.some((o) => o.value === item.account.id)) {
    options.push({
      value: item.account.id,
      label: `${item.account.name} (archived)`,
    });
  }

  const valid = amount !== null && /^\d{4}-\d{2}-\d{2}$/.test(date);
  const submit = () => {
    if (amount === null) return;
    const changes: ConfirmInput = {};
    if (amount !== item.amount_cents) changes.amount_cents = amount;
    if (date !== item.due_on) changes.occurred_on = date;
    if (accountId !== item.account.id) changes.account_id = accountId;
    onConfirm(changes);
  };

  return (
    <form
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
      className="flex flex-col gap-3 rounded-xl bg-slate-50 p-3"
    >
      <MoneyField
        label="Amount"
        cents={amount}
        onChange={setAmount}
        allowZero={false}
        autoFocus
      />
      <div className="grid grid-cols-2 gap-3">
        <DateField
          label="Date"
          value={date}
          onChange={(e) => setDate(e.target.value)}
        />
        <Select
          label="Account"
          options={options}
          value={accountId}
          onChange={(e) => setAccountId(e.target.value)}
        />
      </div>
      <div className="grid grid-cols-2 gap-2">
        <Button variant="secondary" disabled={pending} onClick={onCancel}>
          Cancel
        </Button>
        <Button type="submit" disabled={!valid || pending}>
          {pending ? "Confirming…" : "Confirm"}
        </Button>
      </div>
    </form>
  );
}
