/** A small inline loading indicator for a screen section. */
export function Spinner({ label = "Loading" }: { label?: string }) {
  return (
    <div role="status" aria-label={label} className="flex justify-center py-10">
      <div className="size-7 animate-spin rounded-full border-4 border-slate-200 border-t-teal-700" />
    </div>
  );
}
