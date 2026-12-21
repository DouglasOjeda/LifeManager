import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { authKeys } from "@/core/auth/api";
import {
  currentPath,
  jsonResponse,
  renderApp,
  stubSession,
} from "@/test/renderApp";

async function renderSettings(logout?: () => Response) {
  const { session, fetchMock } = stubSession({
    loggedIn: true,
    extra: {
      "GET /accounts": () => jsonResponse(200, { items: [] }),
      ...(logout ? { "POST /auth/logout": logout } : {}),
    },
  });
  const result = renderApp("/settings");
  await screen.findByText("Ojeda");
  // Stands in for financial data a real screen would have cached.
  result.queryClient.setQueryData(["accounts"], [{ id: "a1" }]);
  return { ...result, session, fetchMock };
}

describe("SettingsPage", () => {
  it("shows the user's name and household", async () => {
    await renderSettings();

    expect(screen.getByText("Douglas")).toBeTruthy();
    expect(screen.getByText("douglas@example.com")).toBeTruthy();
    expect(screen.getByText("Ojeda")).toBeTruthy();
    expect(screen.getByText("Owner")).toBeTruthy();
  });

  it("links to Accounts, Categories, Recurring and the Plan", async () => {
    const user = userEvent.setup();
    const { router } = await renderSettings();
    const nav = screen.getByRole("navigation", { name: "Settings" });

    const links = within(nav).getAllByRole("link");
    expect(links.map((l) => l.getAttribute("href"))).toEqual([
      "/settings/accounts",
      "/settings/categories",
      "/settings/recurring",
      "/budget/plan",
    ]);

    await user.click(within(nav).getByRole("link", { name: /Accounts/ }));
    expect(currentPath(router)).toBe("/settings/accounts");
    expect(await screen.findByText("No accounts yet")).toBeTruthy();
  });

  it.each([
    ["a live session", false],
    ["a session that already expired (401)", true],
  ])("logs out %s: clears the cache and goes to /login", async (_, expired) => {
    const user = userEvent.setup();
    const { router, queryClient, fetchMock, session } = await renderSettings();
    if (expired) session.loggedIn = false;

    await user.click(screen.getByRole("button", { name: "Log out" }));

    await screen.findByRole("heading", { name: "Log in" });
    expect(currentPath(router)).toBe("/login");
    expect(queryClient.getQueryData(["accounts"])).toBeUndefined();
    expect(queryClient.getQueryData(authKeys.me)).toBeNull();
    const logoutCall = fetchMock.mock.calls.find(
      ([url]) => url === "/api/v1/auth/logout",
    );
    expect(logoutCall?.[1]?.method).toBe("POST");
  });

  it("stays put and says so when logout fails", async () => {
    const user = userEvent.setup();
    const { router, queryClient } = await renderSettings(() => {
      throw new TypeError("Failed to fetch");
    });

    await user.click(screen.getByRole("button", { name: "Log out" }));

    expect((await screen.findByRole("alert")).textContent).toContain(
      "Could not log out",
    );
    expect(currentPath(router)).toBe("/settings");
    expect(queryClient.getQueryData(["accounts"])).toEqual([{ id: "a1" }]);
  });
});
