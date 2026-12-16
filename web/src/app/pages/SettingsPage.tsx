import { useLogout, useMe } from "@/core/auth/api";

const roleLabels = {
  owner: "Owner",
  editor: "Editor",
  viewer: "Viewer (read only)",
} as const;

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

      <section className="rounded-2xl border border-slate-200 bg-white p-6">
        <h2 className="text-lg font-semibold text-slate-900">Settings</h2>
        <p className="mt-2 text-slate-600">
          Accounts and categories will be managed here.
        </p>
      </section>
    </div>
  );
}
