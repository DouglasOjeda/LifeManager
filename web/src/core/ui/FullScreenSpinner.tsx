export function FullScreenSpinner() {
  return (
    <div
      role="status"
      aria-label="Loading"
      className="flex min-h-dvh items-center justify-center"
    >
      <div className="size-8 animate-spin rounded-full border-4 border-slate-200 border-t-teal-700" />
    </div>
  );
}
