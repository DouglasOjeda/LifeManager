// Helpers for the ?next= param that carries a user back to where they were
// after logging in.

/** The login URL, carrying `next` when it is somewhere other than home. */
export function loginPath(next?: string): string {
  if (!next || next === "/") return "/login";
  // Slashes are fine in a query string; keeping them makes the URL readable
  // (/login?next=/budget). Everything else (?, &, =, #) is encoded.
  return `/login?next=${encodeURIComponent(next).replaceAll("%2F", "/")}`;
}

/**
 * Where to go after logging in. Only paths inside this app are allowed, so
 * a crafted link like /login?next=//evil.example cannot send the user off
 * site. Anything else, or the login page itself, falls back to home.
 */
export function safeNext(next: string | null): string {
  if (!next || !next.startsWith("/")) return "/";
  if (next.startsWith("//") || next.startsWith("/\\")) return "/";
  if (next === "/login" || /^\/login[/?#]/.test(next)) return "/";
  return next;
}
