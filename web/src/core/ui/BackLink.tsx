import { Link } from "react-router";

/** "‹ Settings" at the top of a sub page, since the top bar has no back button. */
export function BackLink({ to, label }: { to: string; label: string }) {
  return (
    <Link
      to={to}
      className="-ml-2 inline-flex min-h-11 items-center gap-1 rounded-lg px-2 text-sm font-medium text-teal-700 hover:bg-teal-50"
    >
      <span aria-hidden="true" className="text-lg leading-none">
        ‹
      </span>
      {label}
    </Link>
  );
}
