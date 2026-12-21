import { useState, type ReactNode } from "react";
import { useLocation, useNavigationType } from "react-router";
import {
  CanGoBackContext,
  stepHistory,
  type HistoryEntries,
} from "./historyContext";

/**
 * Follows the app's navigations so a page can tell whether Back has an
 * earlier page of the app to go to. The location key alone cannot: the
 * login redirect and the return to `next` are replace navigations, so the
 * first page after logging in has a new key and nothing behind it.
 */
export function HistoryProvider({ children }: { children: ReactNode }) {
  const location = useLocation();
  const type = useNavigationType();
  const [entries, setEntries] = useState<HistoryEntries>(() => ({
    keys: [location.key],
    index: 0,
  }));

  let current = entries;
  if (entries.keys[entries.index] !== location.key) {
    // A navigation happened: update during render, so this render's
    // answer is already right.
    current = stepHistory(entries, type, location.key);
    setEntries(current);
  }

  return (
    <CanGoBackContext value={current.index > 0}>{children}</CanGoBackContext>
  );
}
