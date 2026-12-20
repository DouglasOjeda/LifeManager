import { useRef, type PointerEvent } from "react";

/** How far a finger must travel sideways, in CSS pixels, to change months. */
export const SWIPE_MIN_DISTANCE = 60;
/** Sideways travel must be this many times the vertical travel. */
export const SWIPE_RATIO = 1.5;

export type SwipeDirection = "previous" | "next";

/**
 * Which month a finished swipe asks for, from how far it moved (dx right,
 * dy down), or null when it was too short or mostly vertical (a scroll).
 * Swiping left shows the next month, like turning a page.
 */
export function swipeDirection(dx: number, dy: number): SwipeDirection | null {
  if (Math.abs(dx) < SWIPE_MIN_DISTANCE) return null;
  if (Math.abs(dx) < Math.abs(dy) * SWIPE_RATIO) return null;
  return dx < 0 ? "next" : "previous";
}

/**
 * Pointer handlers for a horizontal swipe. Give the element
 * `touch-action: pan-y` so the browser keeps vertical scrolling (it then
 * cancels the pointer, which drops the swipe) and leaves sideways moves to
 * us. Only touch and pen count: a mouse drag selects text.
 */
export function useSwipe(onSwipe: (direction: SwipeDirection) => void) {
  const start = useRef<{ id: number; x: number; y: number } | null>(null);

  return {
    onPointerDown: (e: PointerEvent) => {
      if (e.pointerType === "mouse" || !e.isPrimary) return;
      start.current = { id: e.pointerId, x: e.clientX, y: e.clientY };
    },
    onPointerUp: (e: PointerEvent) => {
      const s = start.current;
      start.current = null;
      if (!s || s.id !== e.pointerId) return;
      const direction = swipeDirection(e.clientX - s.x, e.clientY - s.y);
      if (direction) onSwipe(direction);
    },
    onPointerCancel: () => {
      start.current = null;
    },
  };
}
