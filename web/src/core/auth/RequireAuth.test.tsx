import { act, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { ApiError, apiFetch } from "@/core/api/client";
import {
  currentPath,
  jsonResponse,
  renderApp,
  stubApi,
  stubLoggedIn,
  stubSession,
  testMe,
  unauthenticated,
} from "@/test/renderApp";
import { authKeys } from "./api";
import { currentMonth, formatMonth } from "@/lib/dates";

describe("RequireAuth", () => {
  it("sends a logged out visitor to /login?next=, then back after login", async () => {
    const user = userEvent.setup();
    stubSession();
    const { router } = renderApp("/budget");

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login?next=/budget");

    await user.type(screen.getByLabelText("Email"), "douglas@example.com");
    await user.type(screen.getByLabelText("Password"), "correct horse battery");
    await user.click(screen.getByRole("button", { name: "Log in" }));

    await screen.findByText(formatMonth(currentMonth()));
    expect(currentPath(router)).toBe("/budget");
  });

  it("keeps the query string in next", async () => {
    stubApi({ "GET /auth/me": unauthenticated });
    const { router } = renderApp("/budget?month=2026-12");

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login?next=/budget%3Fmonth%3D2026-12");
  });

  it("sends a logged out visitor at / to plain /login", async () => {
    stubApi({ "GET /auth/me": unauthenticated });
    const { router } = renderApp("/");

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login");
  });

  it("shows a full screen spinner while the session loads", async () => {
    let answer: (r: Response) => void = () => {};
    stubApi({
      "GET /auth/me": () => new Promise<Response>((r) => (answer = r)),
    });
    renderApp("/budget");

    expect(screen.getByRole("status", { name: "Loading" })).toBeTruthy();
    expect(screen.queryByRole("navigation")).toBeNull();

    act(() => answer(jsonResponse(200, testMe)));
    await screen.findByText(formatMonth(currentMonth()));
    expect(screen.queryByRole("status", { name: "Loading" })).toBeNull();
  });

  it("offers a retry when the session cannot be loaded", async () => {
    const user = userEvent.setup();
    let up = false;
    stubApi({
      "GET /auth/me": () => {
        if (!up) throw new TypeError("Failed to fetch");
        return jsonResponse(200, testMe);
      },
    });
    renderApp("/");

    await screen.findByText("Could not reach Life Manager.");
    up = true;
    await user.click(screen.getByRole("button", { name: "Try again" }));

    await screen.findByText(formatMonth(currentMonth()));
  });

  it("clears cached data and goes to /login when another request gets a 401", async () => {
    // Budget screens prefetch accounts, so /accounts answers like the
    // server: fine while logged in, 401 once the session is gone.
    const loggedIn = () => session.loggedIn;
    const { session } = stubSession({
      loggedIn: true,
      extra: {
        "GET /accounts": () =>
          loggedIn() ? jsonResponse(200, { items: [] }) : unauthenticated(),
      },
    });
    const { router, queryClient } = renderApp("/budget");
    await screen.findByText(formatMonth(currentMonth()));
    queryClient.setQueryData(["accounts"], [{ id: "a1" }]);
    session.loggedIn = false;

    await act(async () => {
      await expect(apiFetch("/accounts")).rejects.toBeInstanceOf(ApiError);
    });

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login?next=/budget");
    expect(queryClient.getQueryData(["accounts"])).toBeUndefined();
    expect(queryClient.getQueryData(authKeys.me)).toBeNull();
  });

  it("clears cached data when a refetch of /me finds the session gone", async () => {
    const { session } = stubSession({ loggedIn: true });
    const { router, queryClient } = renderApp("/settings");
    await screen.findByText("Ojeda");
    queryClient.setQueryData(["accounts"], [{ id: "a1" }]);

    session.loggedIn = false;
    await act(() => queryClient.invalidateQueries({ queryKey: authKeys.me }));

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login?next=/settings");
    expect(queryClient.getQueryData(["accounts"])).toBeUndefined();
  });
});

describe("GuestOnly", () => {
  it("sends a logged in user from /login to home (the budget)", async () => {
    stubLoggedIn();
    const { router } = renderApp("/login");

    await screen.findByText(formatMonth(currentMonth()));
    expect(currentPath(router)).toBe("/budget");
  });

  it("sends a logged in user from /login to next", async () => {
    stubLoggedIn();
    const { router } = renderApp("/login?next=/settings");

    await waitFor(() => expect(currentPath(router)).toBe("/settings"));
  });
});
