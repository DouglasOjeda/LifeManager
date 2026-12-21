import { addMonths } from "@/lib/dates";
import type { PendingOccurrence } from "./api";

/**
 * The pending items the month counts: due on or before its last day. The
 * API's list has every pending item, all due by today.
 */
export function pendingForMonth(
  items: PendingOccurrence[],
  month: string,
): PendingOccurrence[] {
  const nextMonthStart = `${addMonths(month, 1)}-01`;
  return items.filter((p) => p.due_on < nextMonthStart);
}
