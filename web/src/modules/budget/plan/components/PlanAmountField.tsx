import { useRef } from "react";
import { MoneyField } from "@/core/ui/MoneyField";
import type { Entry } from "../planMath";

export interface PlanAmountFieldProps {
  label: string;
  hideLabel?: boolean;
  entry: Entry;
  /** Every keystroke: cents, null when emptied, "invalid" when it does not parse. */
  onEntry: (entry: Entry) => void;
  /** On blur: the row decides whether there is anything to save. */
  onCommit: () => void;
}

/**
 * A MoneyField for one planned amount. An empty field means $0, so a
 * fresh plan is all empty fields to type into, not "0.00" to delete.
 */
export function PlanAmountField({
  label,
  hideLabel,
  entry,
  onEntry,
  onCommit,
}: PlanAmountFieldProps) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <MoneyField
      ref={ref}
      label={label}
      hideLabel={hideLabel}
      cents={typeof entry === "number" ? entry : null}
      onChange={(cents) => {
        // MoneyField says null for both empty and unreadable text; only
        // the text tells them apart.
        if (cents !== null) onEntry(cents);
        else onEntry(ref.current?.value.trim() ? "invalid" : null);
      }}
      onBlur={onCommit}
    />
  );
}
