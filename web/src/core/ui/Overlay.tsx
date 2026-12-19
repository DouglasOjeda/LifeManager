import {
  useEffect,
  useId,
  useRef,
  type CSSProperties,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { createPortal } from "react-dom";

// Open overlays, oldest first. Only the top one reacts to Escape, so a
// confirm dialog over a sheet closes alone.
const stack: string[] = [];

const focusableSelector =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

export interface OverlayProps {
  onClose: () => void;
  /** Labels the dialog for screen readers. */
  labelledBy: string;
  describedBy?: string;
  role?: "dialog" | "alertdialog";
  /** Classes for the positioning wrapper (where the panel sits). */
  placement: string;
  /** Classes for the panel itself. */
  panelClassName: string;
  /** Inline style for the positioning wrapper (Sheet sizes it to the visible screen). */
  style?: CSSProperties;
  children: ReactNode;
}

/**
 * The base of Sheet and ConfirmDialog: a modal panel in a portal over a dim
 * backdrop. Escape or a tap on the backdrop closes it, Tab stays inside,
 * the page behind does not scroll, and focus goes back where it was on
 * close. Render it only while open.
 */
export function Overlay({
  onClose,
  labelledBy,
  describedBy,
  role = "dialog",
  placement,
  panelClassName,
  style,
  children,
}: OverlayProps) {
  const id = useId();
  const panelRef = useRef<HTMLDivElement>(null);
  const onCloseRef = useRef(onClose);
  useEffect(() => {
    onCloseRef.current = onClose;
  });

  useEffect(() => {
    const previous =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    stack.push(id);
    const { overflow } = document.body.style;
    document.body.style.overflow = "hidden";

    // A field with autoFocus already has focus; otherwise focus the panel
    // so screen readers start inside it.
    const panel = panelRef.current;
    if (panel && !panel.contains(document.activeElement)) panel.focus();

    const onKeyDown = (e: globalThis.KeyboardEvent) => {
      if (e.key === "Escape" && stack[stack.length - 1] === id) {
        e.preventDefault();
        onCloseRef.current();
      }
    };
    document.addEventListener("keydown", onKeyDown);

    return () => {
      document.removeEventListener("keydown", onKeyDown);
      stack.splice(stack.indexOf(id), 1);
      if (stack.length === 0) document.body.style.overflow = overflow;
      previous?.focus();
    };
  }, [id]);

  const trapTab = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== "Tab" || !panelRef.current) return;
    const items =
      panelRef.current.querySelectorAll<HTMLElement>(focusableSelector);
    const first = items[0];
    const last = items[items.length - 1];
    if (!first || !last) return;
    if (e.shiftKey && document.activeElement === first) {
      e.preventDefault();
      last.focus();
    } else if (!e.shiftKey && document.activeElement === last) {
      e.preventDefault();
      first.focus();
    }
  };

  return createPortal(
    <div className={`fixed inset-0 z-40 flex ${placement}`} style={style}>
      <div
        aria-hidden="true"
        data-testid="overlay-backdrop"
        className="absolute inset-0 bg-slate-900/40"
        onClick={() => onCloseRef.current()}
      />
      <div
        ref={panelRef}
        role={role}
        aria-modal="true"
        aria-labelledby={labelledBy}
        aria-describedby={describedBy}
        tabIndex={-1}
        onKeyDown={trapTab}
        className={`relative bg-white shadow-xl focus:outline-none ${panelClassName}`}
      >
        {children}
      </div>
    </div>,
    document.body,
  );
}
