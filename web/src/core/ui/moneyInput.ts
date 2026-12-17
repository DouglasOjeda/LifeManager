import { formatCents, parseDollarsToCents } from "@/lib/money";

export interface MoneyInputRules {
  /** Accept "-4.20" and "(4.20)". Default false: the form decides the sign. */
  allowNegative?: boolean;
  /** Accept "0". Default true (a plan can be $0); quick add turns it off. */
  allowZero?: boolean;
}

export type MoneyInputResult =
  { cents: number; error: null } | { cents: null; error: string | null };

/**
 * Reads what was typed in a MoneyField. Empty is not an error (the form
 * decides whether the field is required): it gives `{cents: null, error:
 * null}`. Anything parseDollarsToCents rejects, and negatives or zero when
 * the rules forbid them, give an error message.
 */
export function parseMoneyInput(
  text: string,
  { allowNegative = false, allowZero = true }: MoneyInputRules = {},
): MoneyInputResult {
  if (text.trim() === "") return { cents: null, error: null };
  const cents = parseDollarsToCents(text);
  if (cents === null) {
    return { cents: null, error: "Enter an amount like 12.34" };
  }
  if (cents < 0 && !allowNegative) {
    return { cents: null, error: "Enter the amount without a minus sign" };
  }
  if (cents === 0 && !allowZero) {
    return { cents: null, error: "Enter an amount more than $0" };
  }
  return { cents, error: null };
}

/** Cents as the field shows them, without the "$": 123450 -> "1,234.50". */
export function formatMoneyInput(cents: number): string {
  return formatCents(cents).replace("$", "");
}
