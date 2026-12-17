import { zodResolver } from "@hookform/resolvers/zod";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";
import { formErrors } from "@/core/api/errors";
import { Button } from "@/core/ui/Button";
import { ConfirmDialog } from "@/core/ui/ConfirmDialog";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { Select } from "@/core/ui/Select";
import { Sheet } from "@/core/ui/Sheet";
import { TextField } from "@/core/ui/TextField";
import {
  accountTypes,
  useArchiveAccount,
  useCreateAccount,
  useUnarchiveAccount,
  useUpdateAccount,
  type Account,
  type AccountType,
} from "../api";

// Mirrors the API's validation (010): name 1 to 60 characters after
// trimming, a known type, last4 exactly four digits or nothing.
const accountSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Enter a name")
    .max(60, "Use 60 characters or fewer"),
  type: z.enum(
    accountTypes.map((t) => t.value) as [AccountType, ...AccountType[]],
  ),
  last4: z
    .string()
    .trim()
    .regex(/^(\d{4})?$/, "Enter exactly 4 digits, or leave it empty"),
});

type AccountValues = z.infer<typeof accountSchema>;
const formFields = ["name", "type", "last4"] as const;

export interface AccountSheetProps {
  /** The account to edit, or null to add one. */
  account: Account | null;
  onClose: () => void;
  /** Called after an archive, so the page can offer Undo. */
  onArchived: (account: Account) => void;
}

/**
 * Add or edit an account: name, type, last 4 digits. Editing also offers
 * Archive (with a confirm) or, for an archived account, Unarchive. Render
 * it only while open, so each opening starts from fresh values.
 */
export function AccountSheet({
  account,
  onClose,
  onArchived,
}: AccountSheetProps) {
  const create = useCreateAccount();
  const update = useUpdateAccount();
  const archive = useArchiveAccount();
  const unarchive = useUnarchiveAccount();
  const [general, setGeneral] = useState<string | null>(null);
  const [confirmArchive, setConfirmArchive] = useState(false);

  const {
    register,
    handleSubmit,
    setError,
    formState: { errors },
  } = useForm<AccountValues>({
    resolver: zodResolver(accountSchema),
    defaultValues: {
      name: account?.name ?? "",
      type: account?.type ?? "checking",
      last4: account?.last4 ?? "",
    },
  });

  const showError = (err: unknown) => {
    const { fields, general } = formErrors(err, formFields);
    for (const [field, message] of Object.entries(fields)) {
      setError(field as (typeof formFields)[number], { message });
    }
    setGeneral(general);
  };

  const onSubmit = handleSubmit(async (values) => {
    setGeneral(null);
    const body = {
      name: values.name,
      type: values.type,
      last4: values.last4 === "" ? null : values.last4,
    };
    try {
      if (account) await update.mutateAsync({ id: account.id, ...body });
      else await create.mutateAsync(body);
      onClose();
    } catch (err) {
      showError(err);
    }
  });

  const doArchive = async () => {
    if (!account) return;
    try {
      await archive.mutateAsync(account.id);
      onArchived(account);
      onClose();
    } catch (err) {
      setConfirmArchive(false);
      showError(err);
    }
  };

  const doUnarchive = async () => {
    if (!account) return;
    setGeneral(null);
    try {
      await unarchive.mutateAsync(account.id);
      onClose();
    } catch (err) {
      showError(err);
    }
  };

  const saving = create.isPending || update.isPending;
  const busy = saving || archive.isPending || unarchive.isPending;

  return (
    <Sheet
      open
      onClose={onClose}
      title={account ? "Edit account" : "Add account"}
    >
      <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
        <TextField
          label="Name"
          autoComplete="off"
          autoFocus={!account}
          placeholder="Chase Checking"
          error={errors.name?.message}
          {...register("name")}
        />
        <Select
          label="Type"
          options={accountTypes}
          error={errors.type?.message}
          {...register("type")}
        />
        <TextField
          label="Last 4 digits (optional)"
          inputMode="numeric"
          autoComplete="off"
          maxLength={4}
          placeholder="1234"
          hint="Helps tell cards apart. Never the full number."
          error={errors.last4?.message}
          {...register("last4")}
        />

        {general && <ErrorBanner error={general} />}

        <Button type="submit" disabled={busy}>
          {saving ? "Saving…" : account ? "Save" : "Add account"}
        </Button>

        {account && !account.archived && (
          <Button
            variant="dangerOutline"
            disabled={busy}
            onClick={() => setConfirmArchive(true)}
          >
            Archive account
          </Button>
        )}
        {account?.archived && (
          <Button variant="secondary" disabled={busy} onClick={doUnarchive}>
            {unarchive.isPending ? "Unarchiving…" : "Unarchive account"}
          </Button>
        )}
      </form>

      <ConfirmDialog
        open={confirmArchive}
        title={`Archive ${account?.name ?? "account"}?`}
        message="It will no longer be offered when you add an expense. Past expenses keep it."
        confirmLabel="Archive"
        destructive
        pending={archive.isPending}
        onConfirm={doArchive}
        onCancel={() => setConfirmArchive(false)}
      />
    </Sheet>
  );
}
