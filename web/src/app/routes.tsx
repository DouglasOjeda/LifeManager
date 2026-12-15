import type { RouteObject } from "react-router";
import { Layout } from "./Layout";
import { modules } from "./modules";
import { HomePage } from "./pages/HomePage";
import { NotFoundPage } from "./pages/NotFoundPage";
import { SettingsPage } from "./pages/SettingsPage";
import type { RouteHandle } from "./routeHandle";

const title = (t: string): RouteHandle => ({ title: t });

export const routes: RouteObject[] = [
  {
    path: "/",
    element: <Layout />,
    children: [
      { index: true, element: <HomePage />, handle: title("Home") },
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
        element: <SettingsPage />,
        handle: title("Settings"),
      },
      { path: "*", element: <NotFoundPage />, handle: title("Not found") },
    ],
  },
];
