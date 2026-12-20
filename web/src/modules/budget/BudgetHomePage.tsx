import { Link } from "react-router";

export function BudgetHomePage() {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6">
      <h2 className="text-lg font-semibold text-slate-900">
        Budget coming soon
      </h2>
      <p className="mt-2 text-slate-600">
        Tap + to log an expense; this month's entries are under Expenses. The
        month view arrives in the next updates.
      </p>
      {/* 025's month screen replaces this page and keeps a Plan link. */}
      <Link
        to="/budget/plan"
        className="mt-4 inline-flex min-h-11 items-center font-medium text-teal-700"
      >
        Set up the yearly plan ›
      </Link>
    </section>
  );
}
