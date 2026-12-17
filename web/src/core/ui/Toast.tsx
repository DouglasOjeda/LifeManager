import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ToastContext, type ToastApi, type ToastOptions } from "./toastContext";

const DEFAULT_DURATION_MS = 5000;

interface ShownToast extends ToastOptions {
  /** Changes on every show, so the same message twice restarts the timer. */
  key: number;
}

/**
 * Holds the one toast on screen. The shell wraps every page in it; screens
 * call useToast().show(...).
 */
export function ToastProvider({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<ShownToast | null>(null);

  const dismiss = useCallback(() => setToast(null), []);
  const show = useCallback(
    (t: ToastOptions) => setToast({ ...t, key: Date.now() + Math.random() }),
    [],
  );
  const api = useMemo<ToastApi>(() => ({ show, dismiss }), [show, dismiss]);

  return (
    <ToastContext value={api}>
      {children}
      <div
        role="status"
        aria-live="polite"
        className="pointer-events-none fixed inset-x-0 bottom-[calc(4.5rem+env(safe-area-inset-bottom))] z-50 flex justify-center px-4 md:bottom-6"
      >
        {toast && <ToastView toast={toast} onDismiss={dismiss} />}
      </div>
    </ToastContext>
  );
}

function ToastView({
  toast,
  onDismiss,
}: {
  toast: ShownToast;
  onDismiss: () => void;
}) {
  useEffect(() => {
    const timer = setTimeout(
      onDismiss,
      toast.durationMs ?? DEFAULT_DURATION_MS,
    );
    return () => clearTimeout(timer);
  }, [toast.key, toast.durationMs, onDismiss]);

  return (
    <div className="pointer-events-auto flex max-w-md min-w-0 items-center gap-3 rounded-xl bg-slate-900 py-1 pr-1 pl-4 text-sm text-white shadow-lg">
      <p className="min-w-0 py-2.5">{toast.message}</p>
      {toast.action && (
        <button
          type="button"
          onClick={() => {
            toast.action?.onClick();
            onDismiss();
          }}
          className="min-h-11 shrink-0 rounded-lg px-3 font-semibold text-teal-300 hover:bg-white/10"
        >
          {toast.action.label}
        </button>
      )}
    </div>
  );
}
