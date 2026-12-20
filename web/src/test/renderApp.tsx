import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { vi } from "vitest";
import { routes } from "@/app/routes";
import type { Me } from "@/core/auth/api";

export const testMe: Me = {
  user: { id: "u1", email: "douglas@example.com", display_name: "Douglas" },
  household: { id: "h1", name: "Ojeda", role: "owner" },
};

export function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

export function apiError(status: number, code: string, message: string) {
  return jsonResponse(status, { error: { code, message } });
}

export const unauthenticated = () =>
  apiError(401, "unauthenticated", "authentication required");

export type Handler = (
  init: RequestInit | undefined,
) => Response | Promise<Response>;

/**
 * Answers a request no exact key matched, from its key, or returns
 * undefined to leave it unexpected.
 */
export type Fallback = (
  key: string,
  init: RequestInit | undefined,
) => Response | Promise<Response> | undefined;

/**
 * Stubs global fetch. Keys are "METHOD /path" without the /api/v1 prefix,
 * for example "GET /auth/me". A request with no handler goes to
 * `fallback`; anything still unanswered fails the test.
 */
export function stubApi(
  handlers: Record<string, Handler>,
  fallback?: Fallback,
) {
  const fetchMock = vi.fn<typeof fetch>(async (input, init) => {
    const url = typeof input === "string" ? input : input.toString();
    const key = `${init?.method ?? "GET"} ${url.replace(/^\/api\/v1/, "")}`;
    const handler = handlers[key];
    if (handler) return handler(init);
    const response = await fallback?.(key, init);
    if (!response) throw new Error(`unexpected request: ${key}`);
    return response;
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

/** Stubs /auth/me to answer with this user. */
export function stubLoggedIn(me: Me = testMe) {
  return stubApi({ "GET /auth/me": () => jsonResponse(200, me) });
}

/**
 * Stubs the auth endpoints the way the server behaves: /auth/me answers 401
 * until a login succeeds, logout ends the session, and `session.loggedIn`
 * can be flipped to expire it. Extra handlers are added as is.
 */
export function stubSession(
  options: {
    loggedIn?: boolean;
    me?: Me;
    extra?: Record<string, Handler>;
  } = {},
) {
  const me = options.me ?? testMe;
  const session = { loggedIn: options.loggedIn ?? false };
  const fetchMock = stubApi({
    "GET /auth/me": () =>
      session.loggedIn ? jsonResponse(200, me) : unauthenticated(),
    "POST /auth/login": () => {
      session.loggedIn = true;
      return jsonResponse(200, me);
    },
    "POST /auth/logout": () => {
      if (!session.loggedIn) return unauthenticated();
      session.loggedIn = false;
      return new Response(null, { status: 204 });
    },
    ...options.extra,
  });
  return { session, fetchMock };
}

/** Renders the real app routes at `path`, with a fresh query cache. */
export function renderApp(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  return { router, queryClient };
}

/** The current URL path plus query string. */
export function currentPath(router: ReturnType<typeof createMemoryRouter>) {
  const { pathname, search } = router.state.location;
  return pathname + search;
}
