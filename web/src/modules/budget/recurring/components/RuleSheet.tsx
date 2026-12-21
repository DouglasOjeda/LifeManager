import { zodResolver } from "@hookform/resolvers/zod";
import { useId, useMemo, useState, type ReactNode } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { useAccounts } from "@/core/accounts/api";
import { formErrors } from "@/core/api/errors";
import { useCategoryOptions, type CategoryKind } from "@/core/categories/api";
import { CategoryPicker } from "@/core/categories/CategoryPicker";
import { Button } from "@/core/ui/Button";
import { ConfirmDialog } from "@/core/ui/ConfirmDialog";
import { DateField } from "@/core/ui/DateField";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { MoneyField } from "@/core/ui/MoneyField";
import { Select } from "@/core/ui/Select";
import { Sheet } from "@/core/ui/Sheet";
import { TextField } from "@/core/ui/TextField";
import {
  fieldErrorClass,
  hintClass,
  inputClass,
  labelClass,
} from "@/core/ui/styles";
import { useToast } from "@/core/ui/toastContext";
import { formatLongDate, todayISO } from "@/lib/dates";
import { useEntryHints } from "../../transactions/api";
import {
  useCreateRule,
  useDeleteRule,
  usePauseRule,
  useResumeRule,
  useUpdateRule,
  type RecurringRule,
} from "../api";
import {
  MAX_NAME_LENGTH,
  blankRule,
  changesSchedule,
  createBody,
  ruleSchema,
  updateBody,
  valuesFromRule,
  type RuleFormValues,
} from "../ruleForm";
import { LAST_DAY, catchUpText, dayOptions, monthOptions } from "../schedule";

// The API's field names, so a 400 lands on the right field.
const apiFields = [
  "name",
  "amount_cents",
  "category_id",
  "account_id",
  "cadence",
  "day_of_month",
  "month_of_year",
  "mode",
  "starts_on",
  "ends_on",
] as const;

export interface RuleSheetProps {
  /** The rule to edit. Leave out to add one. */
  rule?: RecurringRule;
  /** Starting values for a new rule, for example from an expense. */
  initialValues?: RuleFormValues;
  onClose: () => void;
}

/** "next on Jan 15, 2027", or nothing when there is no next date. */
function nextText(rule: RecurringRule): string {
  return rule.next_due_on
    ? ` · next on ${formatLongDate(rule.next_due_on)}`
    : "";
}

/**
 * Add or edit a recurring rule (DESIGN.md screen 8). Editing also offers
 * Pause or Resume, and Delete. Render it only while open, so each opening
 * starts from fresh values.
 */
export function RuleSheet({ rule, initialValues, onClose }: RuleSheetProps) {
  const isEdit = rule !== undefined;
  const [today] = useState(() => todayISO());
  const toast = useToast();
  const create = useCreateRule();
  const update = useUpdateRule();
  const pause = usePauseRule();
  const resume = useResumeRule();
  const remove = useDeleteRule();
  const [general, setGeneral] = useState<string | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const {
    control,
    register,
    handleSubmit,
    setValue,
    setError,
    clearErrors,
    formState: { errors },
  } = useForm<RuleFormValues>({
    resolver: zodResolver(ruleSchema),
    defaultValues: rule
      ? valuesFromRule(rule)
      : (initialValues ?? blankRule(today)),
  });
  const [
    kind,
    category_id,
    account_id,
    cadence,
    day_of_month,
    month_of_year,
    mode,
    starts_on,
    ends_on,
  ] = useWatch({
    control,
    name: [
      "kind",
      "category_id",
      "account_id",
      "cadence",
      "day_of_month",
      "month_of_year",
      "mode",
      "starts_on",
      "ends_on",
    ],
  });

  const accounts = useAccounts();
  const hints = useEntryHints(kind);
  const categories = useCategoryOptions({ kind, includeArchived: true });

  // Account: until the person picks one, the last one used, else the first.
  const accountIds = useMemo(
    () => (accounts.data ?? []).map((a) => a.id),
    [accounts.data],
  );
  const lastUsed = hints.data?.last_account_id;
  const autoAccount =
    lastUsed && accountIds.includes(lastUsed)
      ? lastUsed
      : (accountIds[0] ?? "");
  const resolvedAccount = account_id || autoAccount;
  const accountOptions = (accounts.data ?? []).map((a) => ({
    value: a.id,
    label: a.name,
  }));
  if (
    rule &&
    resolvedAccount === rule.account.id &&
    !accountIds.includes(rule.account.id)
  ) {
    // The rule keeps running with an account archived since.
    accountOptions.push({
      value: rule.account.id,
      label: `${rule.account.name} (archived)`,
    });
  }

  // The chosen subcategory, as "Food › Groceries". Archived ones are in
  // the tree asked for here, so a rule (or entry) that uses one still
  // shows it; the picker only offers active ones.
  const categoryLabel =
    category_id === null
      ? null
      : (categories.data?.find((o) => o.id === category_id)?.label ?? null);

  const noun =
    kind === "income"
      ? { one: "income entry", many: "income entries" }
      : { one: "expense", many: "expenses" };
  const catchUp =
    !isEdit && /^\d{4}-\d{2}-\d{2}$/.test(starts_on)
      ? catchUpText(
          {
            cadence,
            day_of_month,
            month_of_year: cadence === "yearly" ? month_of_year : null,
            starts_on,
            ends_on: ends_on === "" ? null : ends_on,
          },
          mode,
          noun,
          today,
        )
      : null;

  const switchKind = (next: CategoryKind) => {
    if (next === kind) return;
    setValue("kind", next);
    // Subcategories belong to one kind.
    setValue("category_id", null);
    clearErrors("category_id");
  };

  const showError = (err: unknown) => {
    const { fields, general } = formErrors(err, apiFields);
    for (const [field, message] of Object.entries(fields)) {
      setError(field as (typeof apiFields)[number], { message });
    }
    setGeneral(general);
  };

  const onSubmit = handleSubmit(async (values) => {
    setGeneral(null);
    try {
      if (rule) {
        const body = updateBody(rule, values);
        if (Object.keys(body).length > 0) {
          const saved = await update.mutateAsync({ id: rule.id, ...body });
          toast.show({
            message: `Saved ${saved.name}${changesSchedule(body) ? nextText(saved) : ""}`,
          });
        }
      } else {
        const saved = await create.mutateAsync(createBody(values));
        toast.show({ message: `Added ${saved.name}${nextText(saved)}` });
      }
      onClose();
    } catch (err) {
      showError(err);
    }
  });

  const togglePause = async () => {
    if (!rule) return;
    setGeneral(null);
    try {
      if (rule.paused) {
        const saved = await resume.mutateAsync(rule.id);
        toast.show({ message: `Resumed ${saved.name}${nextText(saved)}` });
      } else {
        const saved = await pause.mutateAsync(rule.id);
        toast.show({ message: `Paused ${saved.name}` });
      }
      onClose();
    } catch (err) {
      showError(err);
    }
  };

  const doDelete = async () => {
    if (!rule) return;
    try {
      await remove.mutateAsync(rule.id);
      toast.show({ message: `Deleted ${rule.name}` });
      onClose();
    } catch (err) {
      setConfirmDelete(false);
      showError(err);
    }
  };

  const saving = create.isPending || update.isPending;
  const busy =
    saving || pause.isPending || resume.isPending || remove.isPending;
  const kindId = useId();

  return (
    <Sheet
      open
      onClose={onClose}
      title={isEdit ? "Edit recurring" : "New recurring"}
    >
      <form
        noValidate
        onSubmit={(e) => {
          // The account field shows a default the form has not stored yet.
          if (!account_id && resolvedAccount) {
            setValue("account_id", resolvedAccount);
          }
          void onSubmit(e);
        }}
        className="flex flex-col gap-4"
      >
        <div
          role="group"
          aria-labelledby={kindId}
          className="grid grid-cols-2 gap-1 rounded-xl bg-slate-100 p-1"
        >
          <span id={kindId} className="sr-only">
            Type
          </span>
          {(["expense", "income"] as const).map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={kind === k}
              onClick={() => switchKind(k)}
              className={`min-h-11 rounded-lg font-medium ${
                kind === k
                  ? "bg-white text-slate-900 shadow-sm"
                  : "text-slate-600"
              }`}
            >
              {k === "expense" ? "Expense" : "Income"}
            </button>
          ))}
        </div>

        <TextField
          label="Name"
          autoComplete="off"
          autoFocus={!isEdit && !initialValues}
          maxLength={MAX_NAME_LENGTH}
          placeholder="Rent"
          hint="Each entry it adds uses this as its description."
          error={errors.name?.message}
          {...register("name")}
        />

        <Controller
          control={control}
          name="amount_cents"
          render={({ field }) => (
            <MoneyField
              label="Amount"
              cents={field.value}
              onChange={(cents) => {
                field.onChange(cents);
                if (errors.amount_cents) clearErrors("amount_cents");
              }}
              onBlur={field.onBlur}
              ref={field.ref}
              name={field.name}
              allowZero={false}
              error={errors.amount_cents?.message}
            />
          )}
        />

        <div>
          <p className={labelClass} id={`${kindId}-category`}>
            Category
          </p>
          <button
            type="button"
            aria-labelledby={`${kindId}-category ${kindId}-category-value`}
            aria-invalid={errors.category_id ? true : undefined}
            onClick={() => setPickerOpen(true)}
            className={`mt-1 flex items-center justify-between text-left ${inputClass}`}
          >
            <span
              id={`${kindId}-category-value`}
              className={categoryLabel ? "" : "text-slate-500"}
            >
              {categoryLabel ?? "Choose a category"}
            </span>
            <span aria-hidden="true" className="text-slate-400">
              ›
            </span>
          </button>
          {errors.category_id?.message && (
            <p className={fieldErrorClass}>{errors.category_id.message}</p>
          )}
        </div>

        <Select
          label="Account"
          options={
            accountOptions.length > 0
              ? accountOptions
              : [
                  {
                    value: "",
                    label: accounts.isPending ? "Loading…" : "No accounts",
                  },
                ]
          }
          value={resolvedAccount}
          onChange={(e) => {
            setValue("account_id", e.target.value);
            clearErrors("account_id");
          }}
          error={errors.account_id?.message}
        />

        <Segmented
          label="Repeats"
          value={cadence}
          options={[
            { value: "monthly", label: "Monthly" },
            { value: "yearly", label: "Yearly" },
          ]}
          onChange={(next) => {
            setValue("cadence", next);
            clearErrors("month_of_year");
          }}
        />

        <div
          className={
            cadence === "yearly" ? "grid grid-cols-2 gap-3" : "flex flex-col"
          }
        >
          {cadence === "yearly" && (
            <Select
              label="Month"
              options={[{ value: "", label: "Choose…" }, ...monthOptions]}
              value={month_of_year === null ? "" : String(month_of_year)}
              onChange={(e) => {
                setValue(
                  "month_of_year",
                  e.target.value === "" ? null : Number(e.target.value),
                );
                clearErrors("month_of_year");
              }}
              error={errors.month_of_year?.message}
            />
          )}
          <Select
            label="Day"
            options={dayOptions}
            value={String(day_of_month)}
            onChange={(e) => setValue("day_of_month", Number(e.target.value))}
            error={errors.day_of_month?.message}
          />
        </div>
        {cadence === "monthly" &&
          day_of_month > 28 &&
          day_of_month < LAST_DAY && (
            <p className={`-mt-2 ${hintClass}`}>
              In shorter months it falls on the last day.
            </p>
          )}

        <Segmented
          label="When it is due"
          value={mode}
          options={[
            { value: "confirm", label: "Confirm" },
            { value: "auto", label: "Auto" },
          ]}
          onChange={(next) => setValue("mode", next)}
          hint={
            mode === "auto"
              ? "Added on its date by itself."
              : "Waits on the month screen for a one tap confirm."
          }
        />

        <div className="grid grid-cols-2 gap-3">
          <DateField
            label="Starts"
            error={errors.starts_on?.message}
            {...register("starts_on")}
          />
          <DateField
            label="Ends (optional)"
            error={errors.ends_on?.message}
            {...register("ends_on")}
          />
        </div>
        {catchUp && (
          <p aria-live="polite" className="-mt-2 text-sm text-amber-800">
            {catchUp}
          </p>
        )}
        {isEdit && (
          <p className={`-mt-2 ${hintClass}`}>
            Changes apply from the next one on. Entries already added stay as
            they are.
          </p>
        )}

        {general && <ErrorBanner error={general} />}

        <Button type="submit" disabled={busy}>
          {saving ? "Saving…" : isEdit ? "Save changes" : "Add recurring"}
        </Button>

        {rule && (
          <div className="flex flex-col gap-2">
            <div className="grid grid-cols-2 gap-3">
              <Button
                variant="secondary"
                disabled={busy}
                onClick={() => void togglePause()}
              >
                {rule.paused
                  ? resume.isPending
                    ? "Resuming…"
                    : "Resume"
                  : pause.isPending
                    ? "Pausing…"
                    : "Pause"}
              </Button>
              <Button
                variant="dangerOutline"
                disabled={busy}
                onClick={() => setConfirmDelete(true)}
              >
                Delete
              </Button>
            </div>
            <p className={hintClass}>
              {rule.paused
                ? "Resuming skips the dates missed while paused."
                : "Pausing adds anything already due first, then stops."}
            </p>
          </div>
        )}
      </form>

      {pickerOpen && (
        <Sheet
          open
          onClose={() => setPickerOpen(false)}
          title="Choose a category"
        >
          <CategoryPicker
            kind={kind}
            selectedId={category_id}
            autoFocusSearch
            onSelect={(option) => {
              setValue("category_id", option.id);
              clearErrors("category_id");
              setPickerOpen(false);
            }}
          />
        </Sheet>
      )}

      <ConfirmDialog
        open={confirmDelete}
        title={`Delete ${rule?.name ?? "this rule"}?`}
        message="It stops adding entries, and any waiting to be confirmed go away. Expenses it already added stay."
        confirmLabel="Delete"
        destructive
        pending={remove.isPending}
        onConfirm={() => void doDelete()}
        onCancel={() => setConfirmDelete(false)}
      />
    </Sheet>
  );
}

/** A row of two or more buttons where one is on, with a label. */
function Segmented<T extends string>({
  label,
  value,
  options,
  onChange,
  hint,
}: {
  label: string;
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
  hint?: ReactNode;
}) {
  const labelId = useId();
  return (
    <div>
      <p id={labelId} className={labelClass}>
        {label}
      </p>
      <div
        role="group"
        aria-labelledby={labelId}
        className="mt-1 grid grid-cols-2 gap-1 rounded-xl bg-slate-100 p-1"
      >
        {options.map((o) => (
          <button
            key={o.value}
            type="button"
            aria-pressed={value === o.value}
            onClick={() => onChange(o.value)}
            className={`min-h-11 rounded-lg font-medium ${
              value === o.value
                ? "bg-white text-slate-900 shadow-sm"
                : "text-slate-600"
            }`}
          >
            {o.label}
          </button>
        ))}
      </div>
      {hint && <p className={hintClass}>{hint}</p>}
    </div>
  );
}
