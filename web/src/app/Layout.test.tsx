import { render, screen, within } from "@testing-library/react";
import { createMemoryRouter, RouterProvider } from "react-router";
import { describe, expect, it } from "vitest";
import { modules } from "./modules";
import { routes } from "./routes";

function renderAt(path: string) {
  const router = createMemoryRouter(routes, { initialEntries: [path] });
  render(<RouterProvider router={router} />);
  return router;
}

// The sidebar and the tab bar are both in the DOM; CSS picks one by width.
function navs() {
  return screen.getAllByRole("navigation", { name: "Main" });
}

describe("Layout", () => {
  it("shows Home, enabled modules and Settings as links in both navs", () => {
    renderAt("/");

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

  it("shows disabled modules greyed out as coming soon, not as links", () => {
    renderAt("/");

    for (const nav of navs()) {
      for (const name of ["Investments", "Assets"]) {
        const item = within(nav).getByText(name).closest("[aria-disabled]");
        expect(item?.getAttribute("aria-disabled")).toBe("true");
        expect(item?.textContent).toContain("Coming soon");
        expect(within(nav).queryByRole("link", { name })).toBeNull();
      }
    }
  });

  it("builds nav from the registry", () => {
    renderAt("/");

    const sidebarText = navs()[0]?.textContent ?? "";
    for (const m of modules) {
      expect(sidebarText).toContain(m.name);
    }
  });

  it.each([
    ["/", "Home", "Welcome"],
    ["/budget", "Budget", "Budget coming soon"],
    ["/settings", "Settings", "Accounts, categories"],
    ["/nope", "Not found", "Page not found"],
    ["/budget/nope", "Not found", "Page not found"],
    ["/investments", "Not found", "Page not found"],
  ])("renders %s with title %s", (path, title, text) => {
    renderAt(path);

    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe(title);
    expect(screen.getByText(text, { exact: false })).toBeTruthy();
  });

  it("marks the current module as active", () => {
    renderAt("/budget");

    for (const nav of navs()) {
      const link = within(nav).getByRole("link", { name: "Budget" });
      expect(link.getAttribute("aria-current")).toBe("page");
      const home = within(nav).getByRole("link", { name: "Home" });
      expect(home.getAttribute("aria-current")).toBeNull();
    }
  });
});
