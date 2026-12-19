import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { UpdateBanner } from "./UpdateBanner";

const sw = vi.hoisted(() => ({
  needRefresh: false,
  updateServiceWorker: vi.fn(async (_reload?: boolean) => {}),
}));

vi.mock("virtual:pwa-register/react", () => ({
  useRegisterSW: () => ({
    needRefresh: [sw.needRefresh, () => {}],
    offlineReady: [false, () => {}],
    updateServiceWorker: sw.updateServiceWorker,
  }),
}));

beforeEach(() => {
  sw.needRefresh = false;
  sw.updateServiceWorker.mockClear();
});

describe("UpdateBanner", () => {
  it("shows nothing while the app is up to date", () => {
    render(<UpdateBanner />);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows a tap to update banner when a new version is waiting", async () => {
    sw.needRefresh = true;
    render(<UpdateBanner />);

    const banner = screen.getByRole("button", {
      name: "New version available, tap to update",
    });
    expect(sw.updateServiceWorker).not.toHaveBeenCalled();

    await userEvent.click(banner);
    expect(sw.updateServiceWorker).toHaveBeenCalledWith(true);
  });
});
