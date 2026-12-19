// The rules behind the quick add sheet, kept pure so they are easy to test.

import type { CategoryKind } from "@/core/categories/api";
import { formatCents } from "@/lib/money";
import type {
  CreateTransactionInput,
  EntryHints,
  Transaction,
  UpdateTransactionInput,
} from "./api";

/** Matches the API's sanity bound: $1,000,000. */
export const MAX_AMOUNT_CENTS = 100_000_000;
export const MAX_DESCRIPTION_LENGTH = 120;
export const MAX_NOTES_LENGTH = 1000;
export const CHIP_COUNT = 6;

/** What the form holds. Field names match the API so its errors land on them. */
export interface QuickAddValues {
  kind: CategoryKind;
  amount_cents: number | null;
  category_id: string | null;
  account_id: string;
  occurred_on: string;
  description: string;
  is_refund: boolean;
  notes: string;
  original_cents: number | null;
}

/** Only expenses can be refunds. */
export function canRefund(kind: CategoryKind): boolean {
  return kind === "expense";
}

/** Original price is for expenses that are not refunds. */
export function canHaveOriginalPrice(
  kind: CategoryKind,
  isRefund: boolean,
): boolean {
  return kind === "expense" && !isRefund;
}

/**
 * The account to preselect: the one last used for this subcategory, else
 * the one last used at all, else the first account. Each must still be in
 * `accountIds` (the active accounts, in display order). null when there are
 * no accounts.
 */
export function defaultAccountId(
  hints: EntryHints | undefined,
  categoryId: string | null,
  accountIds: string[],
): string | null {
  const candidates = [
    categoryId ? hints?.last_account_by_category[categoryId] : undefined,
    hints?.last_account_id ?? undefined,
    accountIds[0],
  ];
  return (
    candidates.find((id) => id !== undefined && accountIds.includes(id)) ?? null
  );
}

export type OriginalPriceState =
  | { kind: "none" }
  | { kind: "saved"; cents: number }
  | { kind: "error"; message: string };

/**
 * What to show under the original price: nothing until both amounts are
 * there, "You saved $X" when the original is above the amount, an error at
 * or below it.
 */
export function originalPriceState(
  amountCents: number | null,
  originalCents: number | null,
): OriginalPriceState {
  if (amountCents === null || originalCents === null) return { kind: "none" };
  if (originalCents > MAX_AMOUNT_CENTS) {
    return { kind: "error", message: "Enter an amount up to $1,000,000" };
  }
  if (originalCents <= amountCents) {
    return {
      kind: "error",
      message: "The original price must be more than what you paid",
    };
  }
  return { kind: "saved", cents: originalCents - amountCents };
}

/**
 * Save is on once there is an amount and a subcategory (and an account,
 * which is preselected). An original price that is not above the amount
 * keeps it off, since the server would refuse it.
 */
export function canSave(values: QuickAddValues): boolean {
  if (values.amount_cents === null || values.amount_cents <= 0) return false;
  if (values.category_id === null || values.account_id === "") return false;
  if (
    canHaveOriginalPrice(values.kind, values.is_refund) &&
    originalPriceState(values.amount_cents, values.original_cents).kind ===
      "error"
  ) {
    return false;
  }
  return true;
}

export interface Chip {
  id: string;
  name: string;
}

/**
 * The subcategory chips: the hint's top subcategories that are still
 * offered, with the selected one up front when it is not among them (picked
 * from More…, or an edited entry's), CHIP_COUNT at most.
 */
export function chipList(
  topIds: string[],
  names: Map<string, string>,
  selected: Chip | null,
): Chip[] {
  const top = topIds.flatMap((id) => {
    const name = names.get(id);
    return name === undefined ? [] : [{ id, name }];
  });
  const chips =
    selected && !top.some((c) => c.id === selected.id)
      ? [selected, ...top]
      : top;
  return chips.slice(0, CHIP_COUNT);
}

/** The original price to store: only when the entry can have one. */
function originalToSend(values: QuickAddValues): number | null {
  return canHaveOriginalPrice(values.kind, values.is_refund)
    ? values.original_cents
    : null;
}

/** The POST body. Call only when canSave is true. */
export function createBody(values: QuickAddValues): CreateTransactionInput {
  return {
    occurred_on: values.occurred_on,
    amount_cents: values.amount_cents ?? 0,
    category_id: values.category_id ?? "",
    account_id: values.account_id,
    description: values.description.trim(),
    notes: values.notes.trim(),
    is_refund: canRefund(values.kind) && values.is_refund,
    original_cents: originalToSend(values),
  };
}

/**
 * The PATCH body: only what changed. Hiding the original price (switching
 * to income or refund) sends original_cents null, and moving a refund to
 * income sends is_refund false, both in the same request, because the
 * server checks the result as a whole.
 */
export function updateBody(
  tx: Transaction,
  values: QuickAddValues,
): UpdateTransactionInput {
  const next = createBody(values);
  const body: UpdateTransactionInput = {};
  if (next.occurred_on !== tx.occurred_on) body.occurred_on = next.occurred_on;
  if (next.amount_cents !== tx.display_cents) {
    body.amount_cents = next.amount_cents;
  }
  if (next.category_id !== tx.category.id) body.category_id = next.category_id;
  if (next.account_id !== tx.account.id) body.account_id = next.account_id;
  if (next.description !== tx.description) body.description = next.description;
  if (next.notes !== tx.notes) body.notes = next.notes;
  if (next.is_refund !== tx.is_refund) body.is_refund = next.is_refund;
  if (next.original_cents !== tx.original_cents) {
    body.original_cents = next.original_cents;
  }
  return body;
}

/** The form's starting values for an edit. */
export function valuesFromTransaction(tx: Transaction): QuickAddValues {
  return {
    kind: tx.kind,
    amount_cents: tx.display_cents,
    category_id: tx.category.id,
    account_id: tx.account.id,
    occurred_on: tx.occurred_on,
    description: tx.description,
    is_refund: tx.is_refund,
    notes: tx.notes,
    original_cents: tx.original_cents,
  };
}

/** "Saved $45.12 · Groceries", plus " · $6.88 off" when discounted. */
export function savedMessage(tx: Transaction): string {
  const parts = [`Saved ${formatCents(tx.display_cents)}`, tx.category.name];
  if (tx.discount_cents) parts.push(`${formatCents(tx.discount_cents)} off`);
  return parts.join(" · ");
}
