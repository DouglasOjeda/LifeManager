import { Link } from "react-router";
import { useLogout, useMe } from "@/core/auth/api";

const roleLabels = {
  owner: "Owner",
  editor: "Editor",
  viewer: "Viewer (read only)",
} as const;

const links = [
  {
    to: "/settings/accounts",
    label: "Accounts",
    description: "The cards and accounts you pay with",
  },
  {
    to: "/settings/categories",
    label: "Categories",
    description: "Rename groups, add, move and archive subcategories",
  },
  {
    to: "/settings/recurring",
    label: "Recurring",
    description: "Rent, subscriptions and other bills that repeat",
  },
  {
    to: "/budget/plan",
    label: "Plan",
    description: "Plan the year: amounts by category and income",
  },
];

export function SettingsPage() {
  const me = useMe().data;
  const logout = useLogout();

  return (
    <div className="flex flex-col gap-4">
      <section className="rounded-2xl border border-slate-200 bg-white p-6">
        <h2 className="text-lg font-semibold text-slate-900">Profile</h2>
        {me && (
          <dl className="mt-3 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
            <dt className="text-slate-500">Name</dt>
            <dd className="min-w-0 truncate text-slate-900">
              {me.user.display_name}
            </dd>
            <dt className="text-slate-500">Email</dt>
            <dd className="min-w-0 truncate text-slate-900">{me.user.email}</dd>
            <dt className="text-slate-500">Household</dt>
            <dd className="min-w-0 truncate text-slate-900">
              {me.household.name}
            </dd>
            <dt className="text-slate-500">Role</dt>
            <dd className="text-slate-900">{roleLabels[me.household.role]}</dd>
          </dl>
        )}
        <button
          type="button"
          onClick={() => logout.mutate()}
          disabled={logout.isPending}
          className="mt-5 min-h-11 w-full rounded-lg border border-slate-300 px-4 font-medium text-slate-800 disabled:opacity-60 sm:w-auto"
        >
          {logout.isPending ? "Logging out…" : "Log out"}
        </button>
        {logout.isError && (
          <p role="alert" className="mt-2 text-sm text-red-700">
            Could not log out. Check your connection and try again.
          </p>
        )}
      </section>

      <nav aria-label="Settings">
        <ul className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white">
          {links.map((link) => (
            <li key={link.to}>
              <Link
                to={link.to}
                className="flex min-h-14 items-center justify-between gap-3 px-5 py-3 hover:bg-slate-50"
              >
                <span className="flex flex-col">
                  <span className="font-medium text-slate-900">
                    {link.label}
                  </span>
                  <span className="text-sm text-slate-500">
                    {link.description}
                  </span>
                </span>
                <span aria-hidden="true" className="text-xl text-slate-400">
                  ›
                </span>
              </Link>
            </li>
          ))}
        </ul>
      </nav>
    </div>
  );
}
