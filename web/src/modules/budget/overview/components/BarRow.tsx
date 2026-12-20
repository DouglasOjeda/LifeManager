import type { ReactNode } from "react";
import { Link } from "react-router";
import { formatDollars } from "@/lib/money";
import { ProgressBar } from "./ProgressBar";

export interface BarRowProps {
  /** Where tapping the row goes. */
  to?: string;
  name: string;
  /** A small line under the name, for example "3 expenses". */
  detail?: ReactNode;
  actualCents: number;
  /** Leave out to show the actual alone (no plan this year). */
  plannedCents?: number;
  /** Text after the amounts, for example "this year". */
  suffix?: string;
  /** 0 to 100. */
  percent: number;
  over: boolean;
  /** Greyed out: nothing planned and nothing spent. */
  muted?: boolean;
}

/** One category line: name, "$300 / $500" right aligned, and a bar. */
export function BarRow({
  to,
  name,
  detail,
  actualCents,
  plannedCents,
  suffix,
  percent,
  over,
  muted = false,
}: BarRowProps) {
  const body = (
    <>
      <span className="flex items-baseline justify-between gap-3">
        <span className="flex min-w-0 flex-col">
          <span
            className={`truncate font-medium ${muted ? "text-slate-500" : "text-slate-900"}`}
          >
            {name}
          </span>
          {detail && (
            <span className="truncate text-xs text-slate-500">{detail}</span>
          )}
        </span>
        <span className="shrink-0 text-right tabular-nums">
          <span
            className={
              over
                ? "font-medium text-red-700"
                : muted
                  ? "text-slate-500"
                  : "text-slate-900"
            }
          >
            {formatDollars(actualCents)}
          </span>
          {plannedCents !== undefined && (
            <span className="text-slate-500">
              {" "}
              / {formatDollars(plannedCents)}
            </span>
          )}
          {suffix && <span className="text-slate-500"> {suffix}</span>}
        </span>
      </span>
      <ProgressBar percent={percent} over={over} className="mt-2" />
    </>
  );

  const className = "flex min-h-14 flex-col justify-center px-4 py-3";
  return to ? (
    <Link to={to} className={`${className} hover:bg-slate-50`}>
      {body}
    </Link>
  ) : (
    <div className={className}>{body}</div>
  );
}
