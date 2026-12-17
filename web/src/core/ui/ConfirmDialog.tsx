import { useId } from "react";
import { Button } from "./Button";
import { Overlay } from "./Overlay";

export interface ConfirmDialogProps {
  open: boolean;
  title: string;
  message?: string;
  confirmLabel: string;
  cancelLabel?: string;
  /** Red confirm button, for actions that hide or remove things. */
  destructive?: boolean;
  /** Disables the buttons while the action runs. */
  pending?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}

/** Asks "are you sure?" before an action. Centered on every screen size. */
export function ConfirmDialog({
  open,
  title,
  message,
  confirmLabel,
  cancelLabel = "Cancel",
  destructive = false,
  pending = false,
  onConfirm,
  onCancel,
}: ConfirmDialogProps) {
  const titleId = useId();
  const messageId = useId();
  if (!open) return null;
  return (
    <Overlay
      role="alertdialog"
      onClose={onCancel}
      labelledBy={titleId}
      describedBy={message ? messageId : undefined}
      placement="items-center justify-center p-6"
      panelClassName="w-full max-w-sm rounded-2xl p-5"
    >
      <h2 id={titleId} className="text-lg font-semibold">
        {title}
      </h2>
      {message && (
        <p id={messageId} className="mt-2 text-slate-600">
          {message}
        </p>
      )}
      <div className="mt-5 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <Button variant="secondary" onClick={onCancel} disabled={pending}>
          {cancelLabel}
        </Button>
        <Button
          variant={destructive ? "danger" : "primary"}
          onClick={onConfirm}
          disabled={pending}
        >
          {confirmLabel}
        </Button>
      </div>
    </Overlay>
  );
}
