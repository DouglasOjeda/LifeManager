/**
 * A thin bar of how much of a plan is used. Neutral up to the plan, red
 * only when over it. The numbers next to it say the same thing in text,
 * so screen readers skip it.
 */
export function ProgressBar({
  percent,
  over = false,
  className = "",
}: {
  /** 0 to 100. */
  percent: number;
  over?: boolean;
  className?: string;
}) {
  return (
    <div
      aria-hidden="true"
      className={`h-2 overflow-hidden rounded-full bg-slate-100 ${className}`}
    >
      <div
        data-over={over || undefined}
        className={`h-full rounded-full ${over ? "bg-red-600" : "bg-teal-600"}`}
        style={{ width: `${Math.max(0, Math.min(100, percent))}%` }}
      />
    </div>
  );
}
