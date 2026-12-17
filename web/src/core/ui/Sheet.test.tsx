import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { ConfirmDialog } from "./ConfirmDialog";
import { Sheet } from "./Sheet";

function SheetWithConfirm() {
  const [sheet, setSheet] = useState(false);
  const [confirm, setConfirm] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setSheet(true)}>
        Open
      </button>
      <Sheet open={sheet} onClose={() => setSheet(false)} title="Edit">
        <input aria-label="Name" />
        <button type="button" onClick={() => setConfirm(true)}>
          Archive
        </button>
        <ConfirmDialog
          open={confirm}
          title="Archive it?"
          confirmLabel="Yes"
          onConfirm={() => setConfirm(false)}
          onCancel={() => setConfirm(false)}
        />
      </Sheet>
    </>
  );
}

describe("Sheet and ConfirmDialog", () => {
  it("opens as a labelled modal, locks scrolling and restores focus on close", async () => {
    const user = userEvent.setup();
    render(<SheetWithConfirm />);
    const open = screen.getByRole("button", { name: "Open" });

    await user.click(open);
    const dialog = screen.getByRole("dialog", { name: "Edit" });
    expect(dialog.getAttribute("aria-modal")).toBe("true");
    expect(document.activeElement).toBe(dialog);
    expect(document.body.style.overflow).toBe("hidden");

    await user.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(document.body.style.overflow).toBe("");
    expect(document.activeElement).toBe(open);
  });

  it("closes on a tap outside", async () => {
    const user = userEvent.setup();
    render(<SheetWithConfirm />);

    await user.click(screen.getByRole("button", { name: "Open" }));
    await user.click(screen.getByTestId("overlay-backdrop"));

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes only the top overlay on Escape", async () => {
    const user = userEvent.setup();
    render(<SheetWithConfirm />);

    await user.click(screen.getByRole("button", { name: "Open" }));
    await user.click(screen.getByRole("button", { name: "Archive" }));
    expect(
      screen.getByRole("alertdialog", { name: "Archive it?" }),
    ).toBeTruthy();

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(screen.getByRole("dialog", { name: "Edit" })).toBeTruthy();
    expect(document.body.style.overflow).toBe("hidden");

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps Tab inside the panel", async () => {
    const user = userEvent.setup();
    render(<SheetWithConfirm />);

    await user.click(screen.getByRole("button", { name: "Open" }));
    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Close" }),
    );
    await user.tab();
    expect(document.activeElement).toBe(screen.getByLabelText("Name"));
    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Archive" }),
    );
    await user.tab();
    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Close" }),
    );
  });
});
