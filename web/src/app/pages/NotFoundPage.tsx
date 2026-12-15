import { Link } from "react-router";

export function NotFoundPage() {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-6">
      <h2 className="text-lg font-semibold text-slate-900">Page not found</h2>
      <p className="mt-2 text-slate-600">There is nothing at this address.</p>
      <Link
        to="/"
        className="mt-4 inline-flex min-h-11 items-center rounded-lg bg-teal-700 px-4 font-medium text-white"
      >
        Go home
      </Link>
    </section>
  );
}
