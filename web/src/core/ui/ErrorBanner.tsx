import { errorMessage } from "@/core/api/errors";

export interface ErrorBannerProps {
  /** A message, or an error to turn into one. */
  error: unknown;
  onRetry?: () => void;
}

/** A red box for a failed load or save, with an optional Try again. */
export function ErrorBanner({ error, onRetry }: ErrorBannerProps) {
  const message = typeof error === "string" ? error : errorMessage(error);
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-800"
    >
      <p>{message}</p>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="min-h-11 shrink-0 rounded-lg px-3 font-medium text-red-800 underline"
        >
          Try again
        </button>
      )}
    </div>
  );
}
