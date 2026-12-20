import { useId, useState, type Ref } from "react";
import {
  formatMoneyInput,
  parseMoneyInput,
  type MoneyInputRules,
} from "./moneyInput";
import { fieldErrorClass, labelClass } from "./styles";

export interface MoneyFieldProps extends MoneyInputRules {
  label: string;
  /** Keep the label for screen readers only, when the row shows the name. */
  hideLabel?: boolean;
  /** The amount in cents, or null when empty or not valid. */
  cents: number | null;
  /** Called on every keystroke with the parsed cents (null if empty or invalid). */
  onChange: (cents: number | null) => void;
  /** An error from the form (for example "required"). Shown over parse errors. */
  error?: string;
  id?: string;
  name?: string;
  autoFocus?: boolean;
  disabled?: boolean;
  placeholder?: string;
  onBlur?: () => void;
  ref?: Ref<HTMLInputElement>;
}

/**
 * A dollar amount input that works in cents. It keeps the text as typed
 * (so "12." stays while typing), parses it with parseDollarsToCents (never
 * through a float), and tidies it to "1,234.50" on blur. It opens the
 * decimal keypad on phones and uses a 16px font so iOS does not zoom.
 */
export function MoneyField({
  label,
  hideLabel = false,
  cents,
  onChange,
  error,
  id,
  allowNegative,
  allowZero,
  onBlur,
  placeholder = "0.00",
  ...inputProps
}: MoneyFieldProps) {
  const autoId = useId();
  const inputId = id ?? autoId;
  const errorId = `${inputId}-error`;
  const rules = { allowNegative, allowZero };

  const [text, setText] = useState(() =>
    cents === null ? "" : formatMoneyInput(cents),
  );
  const [touched, setTouched] = useState(false);
  const [lastCents, setLastCents] = useState(cents);
  const parsed = parseMoneyInput(text, rules);

  // When the cents prop changes to something other than what the text says,
  // the form set it (a reset, or a value filled in), so show it. When it
  // matches, it is our own onChange coming back, and typing is left alone.
  if (cents !== lastCents) {
    setLastCents(cents);
    if (cents !== parsed.cents) {
      setText(cents === null ? "" : formatMoneyInput(cents));
    }
  }

  const shownError = error ?? (touched ? parsed.error : null) ?? undefined;

  return (
    <div>
      <label htmlFor={inputId} className={hideLabel ? "sr-only" : labelClass}>
        {label}
      </label>
      <div className={hideLabel ? "relative" : "relative mt-1"}>
        <span
          aria-hidden="true"
          className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-slate-500"
        >
          $
        </span>
        <input
          id={inputId}
          type="text"
          inputMode="decimal"
          autoComplete="off"
          value={text}
          placeholder={placeholder}
          aria-invalid={shownError ? true : undefined}
          aria-describedby={shownError ? errorId : undefined}
          onChange={(e) => {
            const next = e.target.value;
            setText(next);
            onChange(parseMoneyInput(next, rules).cents);
          }}
          onBlur={() => {
            setTouched(true);
            if (parsed.cents !== null) setText(formatMoneyInput(parsed.cents));
            onBlur?.();
          }}
          className="block min-h-11 w-full rounded-lg border border-slate-300 bg-white pr-3 pl-7 text-base text-slate-900 tabular-nums focus:border-teal-700 focus:ring-2 focus:ring-teal-700/30 focus:outline-none disabled:bg-slate-100 aria-invalid:border-red-600"
          {...inputProps}
        />
      </div>
      {shownError && (
        <p id={errorId} className={fieldErrorClass}>
          {shownError}
        </p>
      )}
    </div>
  );
}
