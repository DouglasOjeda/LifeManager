import { Navigate, type RouteObject } from "react-router";
import { AccountsSettingsPage } from "@/core/accounts/AccountsSettingsPage";
import { LoginPage } from "@/core/auth/LoginPage";
import { GuestOnly, RequireAuth } from "@/core/auth/RequireAuth";
import { CategoriesSettingsPage } from "@/core/categories/CategoriesSettingsPage";
import { RecurringSettingsPage } from "@/modules/budget/recurring/RecurringSettingsPage";
import { Layout } from "./Layout";
import { modules } from "./modules";
import { NotFoundPage } from "./pages/NotFoundPage";
import { SettingsPage } from "./pages/SettingsPage";
import type { RouteHandle } from "./routeHandle";

const title = (t: string): RouteHandle => ({ title: t });

export const routes: RouteObject[] = [
  // The login page sits outside the shell and is the only public page.
  {
    element: <GuestOnly />,
    children: [{ path: "/login", element: <LoginPage /> }],
  },
  // Everything else needs a session.
  {
    element: <RequireAuth />,
    children: [
      {
        path: "/",
        element: <Layout />,
        children: [
          // Iteration 1 has one module, so home is the budget's month
          // screen. Revisit when a second module arrives: home could become
          // a summary of every module.
          { index: true, element: <Navigate to="/budget" replace /> },
          // Every enabled module is mounted at its basePath, straight from the
          // registry. Disabled modules mount nothing.
          ...modules
            .filter((m) => m.enabled)
            .map((m): RouteObject => ({
              path: m.basePath,
              handle: title(m.name),
              children: m.routes,
            })),
          {
            path: "settings",
            handle: title("Settings"),
            children: [
              { index: true, element: <SettingsPage /> },
              {
                path: "accounts",
                element: <AccountsSettingsPage />,
                handle: title("Accounts"),
              },
              {
                path: "categories",
                element: <CategoriesSettingsPage />,
                handle: title("Categories"),
              },
              {
                path: "recurring",
                element: <RecurringSettingsPage />,
                handle: title("Recurring"),
              },
            ],
          },
          { path: "*", element: <NotFoundPage />, handle: title("Not found") },
        ],
      },
    ],
  },
];
