import type { ReactNode } from "react";
import { NavLink, Outlet, useLocation, useMatches } from "react-router";
import { usePermissions } from "@/core/auth/usePermissions";
import { HistoryProvider } from "@/core/ui/HistoryProvider";
import { ToastProvider } from "@/core/ui/Toast";
import { HomeIcon, SettingsIcon } from "./icons";
import { modules, type ModuleDefinition } from "./modules";
import { isRouteHandle } from "./routeHandle";
import { UpdateBanner } from "./UpdateBanner";

interface NavItem {
  id: string;
  label: string;
  icon: ReactNode;
  path: string;
  enabled: boolean;
}

// Home, then every module in registry order, then Settings.
const navItems: NavItem[] = [
  { id: "home", label: "Home", icon: <HomeIcon />, path: "/", enabled: true },
  ...modules.map((m) => ({
    id: m.id,
    label: m.name,
    icon: m.icon,
    path: m.basePath,
    enabled: m.enabled,
  })),
  {
    id: "settings",
    label: "Settings",
    icon: <SettingsIcon />,
    path: "/settings",
    enabled: true,
  },
];

export function Layout() {
  const title = usePageTitle();
  const activeModule = useActiveModule();
  const { canWrite } = usePermissions();

  return (
    <ToastProvider>
      <div className="min-h-dvh">
        <Sidebar />

        <div className="flex min-h-dvh min-w-0 flex-col md:pl-60">
          <header className="sticky top-0 z-10 border-b border-slate-200 bg-white/95 pt-[env(safe-area-inset-top)] backdrop-blur">
            <div className="mx-auto flex h-14 w-full max-w-3xl items-center gap-3 px-4">
              <h1 className="truncate text-lg font-semibold">{title}</h1>
              {!canWrite && (
                <span className="ml-auto shrink-0 rounded-full bg-amber-100 px-2.5 py-0.5 text-xs font-medium text-amber-800">
                  Read only
                </span>
              )}
            </div>
            {activeModule && activeModule.nav.length > 1 && (
              <ModuleNav module={activeModule} />
            )}
            <UpdateBanner />
          </header>

          <main className="mx-auto w-full max-w-3xl flex-1 px-4 pt-4 pb-[calc(5rem+env(safe-area-inset-bottom))] md:pb-8">
            <HistoryProvider>
              <Outlet />
            </HistoryProvider>
          </main>
        </div>

        <TabBar />
      </div>
    </ToastProvider>
  );
}

/** The deepest matched route with a title wins. */
function usePageTitle(): string {
  const matches = useMatches();
  for (let i = matches.length - 1; i >= 0; i--) {
    const handle = matches[i]?.handle;
    if (isRouteHandle(handle)) return handle.title;
  }
  return "Life Manager";
}

function useActiveModule(): ModuleDefinition | undefined {
  const { pathname } = useLocation();
  return modules.find(
    (m) =>
      m.enabled &&
      (pathname === m.basePath || pathname.startsWith(`${m.basePath}/`)),
  );
}

/** Desktop (>= 768px): left sidebar. */
function Sidebar() {
  return (
    <aside className="fixed inset-y-0 left-0 hidden w-60 flex-col border-r border-slate-200 bg-white md:flex">
      <div className="flex h-14 items-center px-5 text-lg font-bold text-teal-700">
        Life Manager
      </div>
      <nav aria-label="Main" className="flex flex-col gap-1 px-3 py-2">
        {navItems.map((item) =>
          item.enabled ? (
            <NavLink
              key={item.id}
              to={item.path}
              end={item.path === "/"}
              className={({ isActive }) =>
                `flex min-h-11 items-center gap-3 rounded-lg px-3 font-medium ${
                  isActive
                    ? "bg-teal-50 text-teal-800"
                    : "text-slate-700 hover:bg-slate-100"
                }`
              }
            >
              {item.icon}
              {item.label}
            </NavLink>
          ) : (
            <span
              key={item.id}
              aria-disabled="true"
              className="flex min-h-11 cursor-not-allowed items-center gap-3 rounded-lg px-3 font-medium text-slate-400"
            >
              {item.icon}
              <span className="flex flex-col leading-tight">
                {item.label}
                <span className="text-xs font-normal">Coming soon</span>
              </span>
            </span>
          ),
        )}
      </nav>
    </aside>
  );
}

/** Mobile (< 768px): bottom tab bar above the iPhone home indicator. */
function TabBar() {
  return (
    <nav
      aria-label="Main"
      className="fixed inset-x-0 bottom-0 z-10 border-t border-slate-200 bg-white/95 pb-[env(safe-area-inset-bottom)] backdrop-blur md:hidden"
    >
      <ul className="flex">
        {navItems.map((item) => (
          <li key={item.id} className="min-w-0 flex-1">
            {item.enabled ? (
              <NavLink
                to={item.path}
                end={item.path === "/"}
                className={({ isActive }) =>
                  `flex min-h-14 flex-col items-center justify-center gap-0.5 px-1 text-[11px] font-medium ${
                    isActive ? "text-teal-700" : "text-slate-500"
                  }`
                }
              >
                {item.icon}
                <span className="max-w-full truncate">{item.label}</span>
              </NavLink>
            ) : (
              <span
                aria-disabled="true"
                title="Coming soon"
                className="flex min-h-14 flex-col items-center justify-center gap-0.5 px-1 text-[11px] font-medium text-slate-300"
              >
                {item.icon}
                <span className="max-w-full truncate">{item.label}</span>
                <span className="sr-only">Coming soon</span>
              </span>
            )}
          </li>
        ))}
      </ul>
    </nav>
  );
}

/** Sub navigation inside a module, shown when it has more than one page. */
function ModuleNav({ module }: { module: ModuleDefinition }) {
  return (
    <nav
      aria-label={module.name}
      className="mx-auto flex w-full max-w-3xl gap-1 overflow-x-auto px-4 pb-2"
    >
      {module.nav.map((item) => (
        <NavLink
          key={item.path}
          to={item.path}
          end
          className={({ isActive }) =>
            `flex min-h-11 shrink-0 items-center rounded-full px-4 text-sm font-medium ${
              isActive ? "bg-teal-700 text-white" : "text-slate-600"
            }`
          }
        >
          {item.label}
        </NavLink>
      ))}
    </nav>
  );
}
