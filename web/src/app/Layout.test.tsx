import { screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { currentMonth, formatMonth } from "@/lib/dates";
import { currentPath, renderApp, stubLoggedIn, testMe } from "@/test/renderApp";
import { modules } from "./modules";

/** Renders the app logged in and waits for the shell to show. */
async function renderAt(path: string) {
  const result = renderApp(path);
  await screen.findAllByRole("navigation", { name: "Main" });
  return result;
}

// The sidebar and the tab bar are both in the DOM; CSS picks one by width.
function navs() {
  return screen.getAllByRole("navigation", { name: "Main" });
}

beforeEach(() => {
  stubLoggedIn();
});

describe("Layout", () => {
  it("shows Home, enabled modules and Settings as links in both navs", async () => {
    await renderAt("/");

    expect(navs()).toHaveLength(2);
    for (const nav of navs()) {
      const links = within(nav)
        .getAllByRole("link")
        .map((a) => [a.textContent, a.getAttribute("href")]);
      expect(links).toEqual([
        ["Home", "/"],
        ["Budget", "/budget"],
        ["Settings", "/settings"],
      ]);
    }
  });

  it("shows disabled modules greyed out as coming soon, not as links", async () => {
    await renderAt("/");

    for (const nav of navs()) {
      for (const name of ["Investments", "Assets"]) {
        const item = within(nav).getByText(name).closest("[aria-disabled]");
        expect(item?.getAttribute("aria-disabled")).toBe("true");
        expect(item?.textContent).toContain("Coming soon");
        expect(within(nav).queryByRole("link", { name })).toBeNull();
      }
    }
  });

  it("builds nav from the registry", async () => {
    await renderAt("/");

    const sidebarText = navs()[0]?.textContent ?? "";
    for (const m of modules) {
      expect(sidebarText).toContain(m.name);
    }
  });

  it("sends home to the budget, the only module so far", async () => {
    const { router } = await renderAt("/");

    await waitFor(() => expect(currentPath(router)).toBe("/budget"));
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(
      "Budget",
    );
  });

  it.each([
    ["/budget", "Budget", formatMonth(currentMonth())],
    ["/settings", "Settings", "The cards and accounts you pay with"],
    ["/nope", "Not found", "Page not found"],
    ["/budget/nope", "Not found", "Page not found"],
    ["/investments", "Not found", "Page not found"],
  ])("renders %s with title %s", async (path, title, text) => {
    await renderAt(path);

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(title);
    expect(screen.getByText(text, { exact: false })).toBeTruthy();
  });

  it("marks the current module as active", async () => {
    await renderAt("/budget");

    for (const nav of navs()) {
      const link = within(nav).getByRole("link", { name: "Budget" });
      expect(link.getAttribute("aria-current")).toBe("page");
      const home = within(nav).getByRole("link", { name: "Home" });
      expect(home.getAttribute("aria-current")).toBeNull();
    }
  });

  it("shows no Read only badge for an owner or editor", async () => {
    await renderAt("/");

    expect(screen.queryByText("Read only")).toBeNull();
  });

  it("shows a Read only badge in the top bar for a viewer", async () => {
    stubLoggedIn({
      ...testMe,
      household: { ...testMe.household, role: "viewer" },
    });
    await renderAt("/");

    const header = screen.getByRole("banner");
    expect(within(header).getByText("Read only")).toBeTruthy();
  });
});
