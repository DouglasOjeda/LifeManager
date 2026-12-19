import { useId, type ReactNode } from "react";
import { Overlay } from "./Overlay";
import { useVisualViewport } from "./useVisualViewport";

export interface SheetProps {
  open: boolean;
  onClose: () => void;
  title: string;
  children: ReactNode;
}

/**
 * A bottom sheet on a phone, a centered modal from 768px up. The content
 * scrolls when it is taller than the screen. It covers only the visible
 * part of the screen, so on iPhone it sits above the keyboard.
 */
export function Sheet({ open, onClose, title, children }: SheetProps) {
  const titleId = useId();
  const viewport = useVisualViewport();
  if (!open) return null;
  return (
    <Overlay
      onClose={onClose}
      labelledBy={titleId}
      placement="items-end justify-center md:items-center md:p-6"
      style={
        viewport
          ? { top: viewport.top, height: viewport.height, bottom: "auto" }
          : undefined
      }
      panelClassName="flex max-h-[90%] w-full flex-col rounded-t-2xl pb-[env(safe-area-inset-bottom)] md:max-w-md md:rounded-2xl md:pb-0"
    >
      <div className="flex items-center justify-between gap-2 border-b border-slate-100 py-2 pr-2 pl-5">
        <h2 id={titleId} className="truncate text-lg font-semibold">
          {title}
        </h2>
        <button
          type="button"
          aria-label="Close"
          onClick={onClose}
          className="flex size-11 shrink-0 items-center justify-center rounded-full text-slate-500 hover:bg-slate-100"
        >
          <svg
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth={2}
            strokeLinecap="round"
            aria-hidden="true"
            className="size-5"
          >
            <path d="M6 6l12 12M18 6 6 18" />
          </svg>
        </button>
      </div>
      <div className="overflow-y-auto px-5 pt-4 pb-5">{children}</div>
    </Overlay>
  );
}
