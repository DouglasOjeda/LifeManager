import { useEffect, useState } from "react";

export interface ViewportBox {
  /** Distance from the top of the layout viewport, in px. */
  top: number;
  /** Height of the part of the page the person can see, in px. */
  height: number;
}

function read(): ViewportBox | null {
  const vv = window.visualViewport;
  return vv ? { top: vv.offsetTop, height: vv.height } : null;
}

/**
 * The visible part of the screen. On iPhone the keyboard does not shrink
 * the layout viewport, so `position: fixed; bottom: 0` ends up behind the
 * keyboard; only `visualViewport` knows how much is left above it. null
 * where the browser has no visualViewport.
 */
export function useVisualViewport(): ViewportBox | null {
  const [box, setBox] = useState(read);

  useEffect(() => {
    const vv = window.visualViewport;
    if (!vv) return;
    const update = () =>
      setBox((prev) => {
        const next = read();
        return prev &&
          next &&
          prev.top === next.top &&
          prev.height === next.height
          ? prev
          : next;
      });
    update();
    vv.addEventListener("resize", update);
    vv.addEventListener("scroll", update);
    return () => {
      vv.removeEventListener("resize", update);
      vv.removeEventListener("scroll", update);
    };
  }, []);

  return box;
}
