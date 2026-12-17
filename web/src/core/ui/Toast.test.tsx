import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider } from "./Toast";
import { useToast, type ToastOptions } from "./toastContext";

function ShowButton({ toast }: { toast: ToastOptions }) {
  const { show } = useToast();
  return (
    <button type="button" onClick={() => show(toast)}>
      Show
    </button>
  );
}

function renderToast(toast: ToastOptions) {
  render(
    <ToastProvider>
      <ShowButton toast={toast} />
    </ToastProvider>,
  );
}

afterEach(() => {
  vi.useRealTimers();
});

describe("Toast", () => {
  it("shows a message in a live region and hides it after 5 seconds", async () => {
    vi.useFakeTimers();
    renderToast({ message: "Saved $45.12 · Groceries" });

    act(() => screen.getByRole("button", { name: "Show" }).click());
    expect(screen.getByRole("status").textContent).toBe(
      "Saved $45.12 · Groceries",
    );

    act(() => vi.advanceTimersByTime(4999));
    expect(screen.queryByText("Saved $45.12 · Groceries")).not.toBeNull();
    act(() => vi.advanceTimersByTime(1));
    expect(screen.queryByText("Saved $45.12 · Groceries")).toBeNull();
  });

  it("runs the action and closes when the action is tapped", async () => {
    const user = userEvent.setup();
    const onUndo = vi.fn();
    renderToast({
      message: "Archived Amex",
      action: { label: "Undo", onClick: onUndo },
    });

    await user.click(screen.getByRole("button", { name: "Show" }));
    await user.click(screen.getByRole("button", { name: "Undo" }));

    expect(onUndo).toHaveBeenCalledOnce();
    expect(screen.queryByText("Archived Amex")).toBeNull();
  });

  it("fails loudly outside the provider", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    expect(() => render(<ShowButton toast={{ message: "x" }} />)).toThrow(
      "useToast must be used inside ToastProvider",
    );
  });
});
