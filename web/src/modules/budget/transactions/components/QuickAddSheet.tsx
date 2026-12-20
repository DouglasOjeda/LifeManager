import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import { useAccounts } from "@/core/accounts/api";
import { formErrors } from "@/core/api/errors";
import { useCategoryOptions, type CategoryKind } from "@/core/categories/api";
import { CategoryPicker } from "@/core/categories/CategoryPicker";
import { Button } from "@/core/ui/Button";
import { DateField } from "@/core/ui/DateField";
import { ErrorBanner } from "@/core/ui/ErrorBanner";
import { MoneyField } from "@/core/ui/MoneyField";
import { Select } from "@/core/ui/Select";
import { Sheet } from "@/core/ui/Sheet";
import { TextField } from "@/core/ui/TextField";
import { fieldErrorClass, inputClass, labelClass } from "@/core/ui/styles";
import { formatShortDate, todayISO, yesterdayISO } from "@/lib/dates";
import { formatCents } from "@/lib/money";
import {
  useCreateTransaction,
  useEntryHints,
  useUpdateTransaction,
  type Transaction,
} from "../api";
import {
  MAX_AMOUNT_CENTS,
  MAX_DESCRIPTION_LENGTH,
  MAX_NOTES_LENGTH,
  canHaveOriginalPrice,
  canRefund,
  canSave,
  chipList,
  createBody,
  defaultAccountId,
  originalPriceState,
  updateBody,
  valuesFromTransaction,
  type QuickAddValues,
} from "../quickAdd";

const maxAmountMessage = "Enter an amount up to $1,000,000";

// Mirrors the API's checks that the sheet does not already prevent (020).
// Required fields and the original price rule are handled by canSave, so
// Save stays off until they are right.
const quickAddSchema = z.object({
  kind: z.enum(["expense", "income"]),
  amount_cents: z.number().max(MAX_AMOUNT_CENTS, maxAmountMessage).nullable(),
  category_id: z.string().nullable(),
  account_id: z.string(),
  occurred_on: z.string().regex(/^\d{4}-\d{2}-\d{2}$/, "Pick a date"),
  description: z
    .string()
    .trim()
    .max(MAX_DESCRIPTION_LENGTH, "Use 120 characters or fewer"),
  is_refund: z.boolean(),
  notes: z
    .string()
    .trim()
    .max(MAX_NOTES_LENGTH, "Use 1,000 characters or fewer"),
  original_cents: z.number().nullable(),
}) satisfies z.ZodType<QuickAddValues>;

// The API's field names, so a 400 lands on the right field.
const apiFields = [
  "amount_cents",
  "category_id",
  "account_id",
  "occurred_on",
  "description",
  "notes",
  "is_refund",
  "original_cents",
] as const;

export interface QuickAddSheetProps {
  /** The entry to edit. Leave out to add one. */
  transaction?: Transaction;
  /** Preselects this subcategory, for example from a subcategory screen. */
  initialCategory?: { id: string; kind: CategoryKind };
  /** The More… picker opens scrolled to this parent. */
  initialParentId?: string;
  /** Starts on this kind when no subcategory is preselected. */
  initialKind?: CategoryKind;
  onClose: () => void;
  /**
   * Called after a save that changed something, with the saved entry and
   * whether it is new. The sheet closes itself.
   */
  onSaved: (tx: Transaction, created: boolean) => void;
}

/**
 * Quick add (DESIGN.md screen 5): the fastest way to log an expense, and
 * also the edit form. Render it only while open, so each opening starts
 * fresh.
 */
export function QuickAddSheet({
  transaction,
  initialCategory,
  initialParentId,
  initialKind,
  onClose,
  onSaved,
}: QuickAddSheetProps) {
  const isEdit = transaction !== undefined;
  const [today] = useState(() => todayISO());
  const [yesterday] = useState(() => yesterdayISO());

  const {
    control,
    register,
    handleSubmit,
    setValue,
    setError,
    clearErrors,
    formState: { errors },
  } = useForm<QuickAddValues>({
    resolver: zodResolver(quickAddSchema),
    defaultValues: transaction
      ? valuesFromTransaction(transaction)
      : {
          kind: initialCategory?.kind ?? initialKind ?? "expense",
          amount_cents: null,
          category_id: initialCategory?.id ?? null,
          // "" means automatic: the default account for the subcategory.
          account_id: "",
          occurred_on: today,
          description: "",
          is_refund: false,
          notes: "",
          original_cents: null,
        },
  });
  const [
    kind,
    amount_cents,
    category_id,
    account_id,
    occurred_on,
    description,
    is_refund,
    notes,
    original_cents,
  ] = useWatch({
    control,
    name: [
      "kind",
      "amount_cents",
      "category_id",
      "account_id",
      "occurred_on",
      "description",
      "is_refund",
      "notes",
      "original_cents",
    ],
  });
  const values: QuickAddValues = {
    kind,
    amount_cents,
    category_id,
    account_id,
    occurred_on,
    description,
    is_refund,
    notes,
    original_cents,
  };

  const hints = useEntryHints(kind);
  const accounts = useAccounts();
  const categories = useCategoryOptions({ kind });
  const create = useCreateTransaction();
  const update = useUpdateTransaction();
  const [general, setGeneral] = useState<string | null>(null);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(
    () =>
      transaction !== undefined &&
      (transaction.notes !== "" || transaction.original_cents !== null),
  );
  const [pickingDate, setPickingDate] = useState(
    () => values.occurred_on !== today && values.occurred_on !== yesterday,
  );

  // Account: until the person picks one, it follows the subcategory.
  const accountIds = useMemo(
    () => (accounts.data ?? []).map((a) => a.id),
    [accounts.data],
  );
  const autoAccount =
    defaultAccountId(hints.data, values.category_id, accountIds) ?? "";
  const resolved: QuickAddValues = {
    ...values,
    account_id: values.account_id || autoAccount,
  };

  const accountOptions = (accounts.data ?? []).map((a) => ({
    value: a.id,
    label: a.name,
  }));
  if (
    transaction &&
    resolved.account_id === transaction.account.id &&
    !accountIds.includes(transaction.account.id)
  ) {
    // An old entry whose account was archived later keeps it.
    accountOptions.push({
      value: transaction.account.id,
      label: `${transaction.account.name} (archived)`,
    });
  }

  // Chips: the hint's top subcategories plus the selected one.
  const names = useMemo(
    () =>
      new Map(
        (categories.data ?? [])
          .filter((o) => !o.archived)
          .map((o) => [o.id, o.name]),
      ),
    [categories.data],
  );
  const selectedName =
    values.category_id === null
      ? undefined
      : (names.get(values.category_id) ??
        (transaction?.category.id === values.category_id
          ? transaction.category.name
          : undefined));
  const chips = chipList(
    hints.data?.top_categories ?? [],
    names,
    values.category_id !== null && selectedName !== undefined
      ? { id: values.category_id, name: selectedName }
      : null,
  );
  const chipsLoading = hints.isPending || categories.isPending;

  const showRefund = canRefund(kind);
  const showOriginal = canHaveOriginalPrice(kind, values.is_refund);
  const original = originalPriceState(
    values.amount_cents,
    values.original_cents,
  );
  const saving = create.isPending || update.isPending;
  const saveEnabled = canSave(resolved) && !saving;

  const switchKind = (next: CategoryKind) => {
    if (next === kind) return;
    setValue("kind", next);
    // Subcategories belong to one kind, and only expenses can be refunds.
    setValue("category_id", null);
    setValue("is_refund", false);
    clearErrors();
  };

  const selectCategory = (id: string) => {
    setValue("category_id", id);
    clearErrors("category_id");
  };

  const dateChoice = pickingDate
    ? "pick"
    : values.occurred_on === today
      ? "today"
      : "yesterday";
  const occurredOn = register("occurred_on");
  const dateRef = useRef<HTMLInputElement | null>(null);
  // Set when the person chooses "Pick a date…", so the date field opens
  // then, and not when an edit of an old entry starts with it showing.
  const openDatePicker = useRef(false);
  useEffect(() => {
    const input = dateRef.current;
    if (!pickingDate || !input || !openDatePicker.current) return;
    openDatePicker.current = false;
    input.focus();
    try {
      input.showPicker();
    } catch {
      // Not allowed or not supported here; the focused field is enough.
    }
  }, [pickingDate]);

  const onSubmit = handleSubmit(async (submitted) => {
    const final: QuickAddValues = {
      ...submitted,
      account_id: submitted.account_id || autoAccount,
    };
    if (!canSave(final)) return;
    setGeneral(null);
    try {
      if (transaction) {
        const body = updateBody(transaction, final);
        if (Object.keys(body).length > 0) {
          const saved = await update.mutateAsync({
            id: transaction.id,
            ...body,
          });
          onSaved(saved, false);
        }
      } else {
        const saved = await create.mutateAsync(createBody(final));
        onSaved(saved, true);
      }
      onClose();
    } catch (err) {
      // Everything typed stays; the message shows in the sheet.
      const { fields, general } = formErrors(err, apiFields);
      for (const [field, message] of Object.entries(fields)) {
        setError(field as (typeof apiFields)[number], { message });
      }
      setGeneral(general);
    }
  });

  const kindLabel = kind === "income" ? "income" : "expense";
  const chipsId = useId();
  const notesId = useId();

  return (
    <Sheet
      open
      onClose={onClose}
      title={`${isEdit ? "Edit" : "Add"} ${kindLabel}`}
    >
      <form noValidate onSubmit={onSubmit} className="flex flex-col gap-4">
        <div
          role="group"
          aria-label="Type"
          className="grid grid-cols-2 gap-1 rounded-xl bg-slate-100 p-1"
        >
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
              autoFocus={!isEdit}
              error={errors.amount_cents?.message}
            />
          )}
        />

        <div role="group" aria-labelledby={chipsId}>
          <p id={chipsId} className={labelClass}>
            Category
          </p>
          <div className="mt-1 flex flex-wrap gap-2">
            {chipsLoading &&
              chips.length === 0 &&
              [0, 1, 2].map((i) => (
                <span
                  key={i}
                  aria-hidden="true"
                  className="h-11 w-24 animate-pulse rounded-full bg-slate-100"
                />
              ))}
            {chips.map((chip) => {
              const selected = chip.id === values.category_id;
              return (
                <button
                  key={chip.id}
                  type="button"
                  aria-pressed={selected}
                  onClick={() => selectCategory(chip.id)}
                  className={`min-h-11 rounded-full border px-4 font-medium ${
                    selected
                      ? "border-teal-700 bg-teal-700 text-white"
                      : "border-slate-300 bg-white text-slate-800 hover:bg-slate-50"
                  }`}
                >
                  {chip.name}
                </button>
              );
            })}
            <button
              type="button"
              onClick={() => setPickerOpen(true)}
              className="min-h-11 rounded-full border border-dashed border-slate-300 px-4 font-medium text-teal-700 hover:bg-teal-50"
            >
              More…
            </button>
          </div>
          {errors.category_id?.message && (
            <p className={fieldErrorClass}>{errors.category_id.message}</p>
          )}
        </div>

        <div className="grid grid-cols-2 gap-3">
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
            value={resolved.account_id}
            onChange={(e) => {
              setValue("account_id", e.target.value);
              clearErrors("account_id");
            }}
            error={errors.account_id?.message}
          />
          <Select
            label="Date"
            options={[
              { value: "today", label: "Today" },
              { value: "yesterday", label: "Yesterday" },
              {
                value: "pick",
                label: pickingDate
                  ? formatShortDate(values.occurred_on) || "Pick a date…"
                  : "Pick a date…",
              },
            ]}
            value={dateChoice}
            onChange={(e) => {
              const choice = e.target.value;
              if (choice === "pick") {
                openDatePicker.current = true;
                setPickingDate(true);
                return;
              }
              setPickingDate(false);
              setValue("occurred_on", choice === "today" ? today : yesterday);
              clearErrors("occurred_on");
            }}
            error={pickingDate ? undefined : errors.occurred_on?.message}
          />
        </div>
        {pickingDate && (
          <DateField
            label="Pick a date"
            error={errors.occurred_on?.message}
            {...occurredOn}
            ref={(el) => {
              occurredOn.ref(el);
              dateRef.current = el;
            }}
          />
        )}
        {!accounts.isPending && accountOptions.length === 0 && (
          <p className="text-sm text-slate-600">
            Add an account in Settings › Accounts first.
          </p>
        )}

        <TextField
          label="Description (optional)"
          autoComplete="off"
          maxLength={MAX_DESCRIPTION_LENGTH}
          error={errors.description?.message}
          {...register("description")}
        />

        <div className="flex items-center justify-between gap-3">
          <button
            type="button"
            aria-expanded={moreOpen}
            onClick={() => setMoreOpen((open) => !open)}
            className="-ml-2 min-h-11 rounded-lg px-2 text-sm font-medium text-teal-700 hover:bg-teal-50"
          >
            {moreOpen ? "Less" : "More"}
          </button>
          {showRefund && (
            <label className="flex min-h-11 items-center gap-2 text-sm font-medium text-slate-700">
              <input
                type="checkbox"
                className="size-5 accent-teal-700"
                {...register("is_refund")}
              />
              Refund
            </label>
          )}
        </div>
        {errors.is_refund?.message && (
          <p className={fieldErrorClass}>{errors.is_refund.message}</p>
        )}

        {moreOpen && (
          <div className="flex flex-col gap-4">
            <div>
              <label htmlFor={notesId} className={labelClass}>
                Notes
              </label>
              <textarea
                id={notesId}
                rows={2}
                maxLength={MAX_NOTES_LENGTH}
                aria-invalid={errors.notes ? true : undefined}
                className={`mt-1 py-2 ${inputClass}`}
                {...register("notes")}
              />
              {errors.notes?.message && (
                <p className={fieldErrorClass}>{errors.notes.message}</p>
              )}
            </div>
            {showOriginal && (
              <div>
                <Controller
                  control={control}
                  name="original_cents"
                  render={({ field }) => (
                    <MoneyField
                      label="Original price"
                      cents={field.value}
                      onChange={(cents) => {
                        field.onChange(cents);
                        if (errors.original_cents) {
                          clearErrors("original_cents");
                        }
                      }}
                      onBlur={field.onBlur}
                      ref={field.ref}
                      name={field.name}
                      allowZero={false}
                      error={
                        errors.original_cents?.message ??
                        (original.kind === "error"
                          ? original.message
                          : undefined)
                      }
                    />
                  )}
                />
                {original.kind === "saved" && (
                  <p
                    aria-live="polite"
                    className="mt-1 text-sm font-medium text-teal-700"
                  >
                    You saved {formatCents(original.cents)}
                  </p>
                )}
              </div>
            )}
          </div>
        )}

        {general && <ErrorBanner error={general} />}

        <Button type="submit" disabled={!saveEnabled}>
          {saving ? "Saving…" : isEdit ? "Save changes" : "Save"}
        </Button>
      </form>

      {pickerOpen && (
        <Sheet
          open
          onClose={() => setPickerOpen(false)}
          title="Choose a category"
        >
          <CategoryPicker
            kind={kind}
            selectedId={values.category_id}
            scrollToParentId={initialParentId}
            // The keyboard would cover the parent it scrolled to.
            autoFocusSearch={!initialParentId}
            onSelect={(option) => {
              selectCategory(option.id);
              setPickerOpen(false);
            }}
          />
        </Sheet>
      )}
    </Sheet>
  );
}
