import { Link, useLocation, useNavigate } from "react-router";

/**
 * "‹ Settings" at the top of a sub page, since the top bar has no back
 * button. With `history`, a page reached from several places goes back to
 * wherever it was opened from, and only to `to` when it was opened first
 * (a reload or a shared link).
 */
export function BackLink({
  to,
  label,
  history = false,
}: {
  to: string;
  label: string;
  history?: boolean;
}) {
  const navigate = useNavigate();
  const location = useLocation();
  // The first page of a visit has the key "default".
  const goBack = history && location.key !== "default";
  return (
    <Link
      to={to}
      onClick={
        goBack
          ? (e) => {
              e.preventDefault();
              void navigate(-1);
            }
          : undefined
      }
      className="-ml-2 inline-flex min-h-11 items-center gap-1 rounded-lg px-2 text-sm font-medium text-teal-700 hover:bg-teal-50"
    >
      <span aria-hidden="true" className="text-lg leading-none">
        ‹
      </span>
      {label}
    </Link>
  );
}
