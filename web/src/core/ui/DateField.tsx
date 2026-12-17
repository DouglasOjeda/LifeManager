import { useId, type InputHTMLAttributes, type Ref } from "react";
import { fieldErrorClass, inputClass, labelClass } from "./styles";

export interface DateFieldProps extends Omit<
  InputHTMLAttributes<HTMLInputElement>,
  "type"
> {
  label: string;
  error?: string;
  ref?: Ref<HTMLInputElement>;
}

/**
 * A labelled native date input. Its value is a calendar date as
 * "YYYY-MM-DD", which is what the API takes for DATE columns.
 */
export function DateField({
  label,
  error,
  id,
  className = "",
  ...props
}: DateFieldProps) {
  const autoId = useId();
  const inputId = id ?? autoId;
  const errorId = `${inputId}-error`;

  return (
    <div className={className}>
      <label htmlFor={inputId} className={labelClass}>
        {label}
      </label>
      <input
        id={inputId}
        type="date"
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? errorId : undefined}
        className={`mt-1 ${inputClass}`}
        {...props}
      />
      {error && (
        <p id={errorId} className={fieldErrorClass}>
          {error}
        </p>
      )}
    </div>
  );
}
