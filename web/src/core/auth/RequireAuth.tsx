import { useEffect } from "react";
import { Navigate, Outlet, useLocation, useSearchParams } from "react-router";
import { setUnauthorizedHandler } from "@/core/api/client";
import { FullScreenSpinner } from "@/core/ui/FullScreenSpinner";
import { useEndSession, useMe } from "./api";
import { safeNext } from "./redirect";

/**
 * Layout route around every page except /login. Shows a spinner while the
 * session loads and sends a logged out user to /login?next=<this page>.
 * While mounted it also handles a 401 from any API call the same way.
 */
export function RequireAuth() {
  const me = useMe();
  const location = useLocation();
  const endSession = useEndSession();
  const here = location.pathname + location.search;

  useEffect(() => {
    setUnauthorizedHandler(() => endSession(here));
    return () => setUnauthorizedHandler(null);
  }, [endSession, here]);

  // Logged out, either on first load or because a refetch of /me found the
  // session gone. Ending the session clears any cached data on the way out.
  const loggedOut = me.data === null;
  useEffect(() => {
    if (loggedOut) endSession(here);
  }, [loggedOut, endSession, here]);

  if (me.data) return <Outlet />;
  if (me.isError && me.data === undefined) {
    return <SessionLoadError onRetry={() => void me.refetch()} />;
  }
  return <FullScreenSpinner />;
}

/** Layout route around /login: a logged in user is sent on to the app. */
export function GuestOnly() {
  const me = useMe();
  const [searchParams] = useSearchParams();

  if (me.isPending) return <FullScreenSpinner />;
  if (me.data) {
    return <Navigate to={safeNext(searchParams.get("next"))} replace />;
  }
  return <Outlet />;
}

function SessionLoadError({ onRetry }: { onRetry: () => void }) {
  return (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-4 p-6 text-center">
      <p className="text-slate-700">Could not reach Life Manager.</p>
      <button
        type="button"
        onClick={onRetry}
        className="min-h-11 rounded-lg bg-teal-700 px-5 font-medium text-white"
      >
        Try again
      </button>
    </div>
  );
}
