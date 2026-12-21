import { createContext, useContext } from "react";
import { NavigationType, useLocation } from "react-router";

/** The history entries this tab has had in the app, and where it is now. */
export interface HistoryEntries {
  keys: string[];
  index: number;
}

/**
 * Moves the entries along for a navigation to `key`. A push drops anything
 * forward of the current entry, a replace swaps the current entry, and a
 * pop (Back or Forward) moves to the entry it lands on. A pop to an entry
 * from before the app started tracking starts over from there.
 */
export function stepHistory(
  entries: HistoryEntries,
  type: NavigationType,
  key: string,
): HistoryEntries {
  switch (type) {
    case NavigationType.Push: {
      const keys = [...entries.keys.slice(0, entries.index + 1), key];
      return { keys, index: keys.length - 1 };
    }
    case NavigationType.Replace: {
      const keys = [...entries.keys];
      keys[entries.index] = key;
      return { keys, index: entries.index };
    }
    default: {
      const index = entries.keys.indexOf(key);
      return index >= 0
        ? { keys: entries.keys, index }
        : { keys: [key], index: 0 };
    }
  }
}

/** Set by HistoryProvider: whether the current entry has one before it. */
export const CanGoBackContext = createContext<boolean | null>(null);

/**
 * Whether there is an earlier page of the app to go back to. Outside a
 * HistoryProvider it falls back to "this is not the first page of the
 * visit".
 */
export function useCanGoBack(): boolean {
  const tracked = useContext(CanGoBackContext);
  const location = useLocation();
  return tracked ?? location.key !== "default";
}
