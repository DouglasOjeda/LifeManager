import { createContext, useContext } from "react";

export interface ToastOptions {
  message: string;
  /** A button in the toast, for example Undo. Tapping it closes the toast. */
  action?: { label: string; onClick: () => void };
  /** How long it stays, in milliseconds. Default 5000. */
  durationMs?: number;
}

export interface ToastApi {
  /** Shows a toast, replacing any toast already showing. */
  show: (toast: ToastOptions) => void;
  dismiss: () => void;
}

export const ToastContext = createContext<ToastApi | null>(null);

/** Shows short messages at the bottom of the screen. Needs ToastProvider. */
export function useToast(): ToastApi {
  const api = useContext(ToastContext);
  if (!api) throw new Error("useToast must be used inside ToastProvider");
  return api;
}
