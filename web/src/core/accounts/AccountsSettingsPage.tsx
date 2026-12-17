import { useState } from "react";
import { usePermissions } from "@/core/auth/usePermissions";
import { errorMessage } from "@/core/api/errors";
import { BackLink } from "@/core/ui/BackLink";
import { Button } from "@/core/ui/Button";
import { EmptyState } from "@/core/ui/EmptyState";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Spinner } from "@/core/ui/Spinner";
import { Switch } from "@/core/ui/Switch";
import { useToast } from "@/core/ui/toastContext";
import {
  accountTypeLabel,
  accountTypes,
  useAccounts,
  useUnarchiveAccount,
  type Account,
} from "./api";
import { AccountSheet } from "./components/AccountSheet";

/** Settings → Accounts: the labels every expense picks from. */
export function AccountsSettingsPage() {
  const { canWrite } = usePermissions();
  const [showArchived, setShowArchived] = useState(false);
  const accounts = useAccounts({ includeArchived: showArchived });
  const unarchive = useUnarchiveAccount();
  const toast = useToast();
  // null: closed, "new": adding, an account: editing it.
  const [editing, setEditing] = useState<Account | "new" | null>(null);

  const onArchived = (account: Account) =>
    toast.show({
      message: `Archived ${account.name}`,
      action: {
        label: "Undo",
        onClick: () =>
          unarchive.mutate(account.id, {
            onError: (err) => toast.show({ message: errorMessage(err) }),
          }),
      },
    });

  return (
    <div className="flex flex-col gap-4">
      <BackLink to="/settings" label="Settings" />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-44 flex-1">
          <Switch
            label="Show archived"
            checked={showArchived}
            onChange={setShowArchived}
          />
        </div>
        {canWrite && (
          <Button onClick={() => setEditing("new")}>Add account</Button>
        )}
      </div>

      {accounts.isPending && <Spinner label="Loading accounts" />}
      {accounts.isError && (
        <ErrorBanner
          error={accounts.error}
          onRetry={() => void accounts.refetch()}
        />
      )}
      {accounts.data?.length === 0 && (
        <EmptyState
          title="No accounts yet"
          message="Add the cards and accounts you pay with, like Chase Checking or Amex."
        />
      )}

      {accounts.data &&
        accountTypes.map(({ value, label }) => {
          const group = accounts.data.filter((a) => a.type === value);
          if (group.length === 0) return null;
          return (
            <section key={value} aria-labelledby={`accounts-${value}`}>
              <h2
                id={`accounts-${value}`}
                className="px-1 pb-1 text-sm font-semibold text-slate-500"
              >
                {label}
              </h2>
              <ul className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white">
                {group.map((account) => (
                  <li key={account.id}>
                    <AccountRow
                      account={account}
                      onEdit={canWrite ? () => setEditing(account) : undefined}
                    />
                  </li>
                ))}
              </ul>
            </section>
          );
        })}

      {editing !== null && (
        <AccountSheet
          account={editing === "new" ? null : editing}
          onClose={() => setEditing(null)}
          onArchived={onArchived}
        />
      )}
    </div>
  );
}

function AccountRow({
  account,
  onEdit,
}: {
  account: Account;
  /** Missing for viewers: the row is then plain text. */
  onEdit?: () => void;
}) {
  const details = [
    accountTypeLabel(account.type),
    account.last4 ? `•••• ${account.last4}` : null,
  ]
    .filter(Boolean)
    .join(" · ");

  const content = (
    <>
      <span className="flex min-w-0 flex-col">
        <span className="truncate font-medium text-slate-900">
          {account.name}
        </span>
        <span className="text-sm text-slate-500">{details}</span>
      </span>
      {account.archived && (
        <span className="shrink-0 rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-medium text-slate-600">
          Archived
        </span>
      )}
    </>
  );
  const rowClass =
    "flex min-h-14 w-full items-center justify-between gap-3 px-4 py-2 text-left";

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
