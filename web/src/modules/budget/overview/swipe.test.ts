import { describe, expect, it } from "vitest";
import { SWIPE_MIN_DISTANCE, swipeDirection } from "./swipe";

describe("swipeDirection", () => {
  it("swiping left shows the next month, right the previous", () => {
    expect(swipeDirection(-120, 10)).toBe("next");
    expect(swipeDirection(120, -10)).toBe("previous");
  });

  it("ignores swipes shorter than the minimum distance", () => {
    expect(swipeDirection(-(SWIPE_MIN_DISTANCE - 1), 0)).toBeNull();
    expect(swipeDirection(SWIPE_MIN_DISTANCE - 1, 0)).toBeNull();
    expect(swipeDirection(-SWIPE_MIN_DISTANCE, 0)).toBe("next");
    expect(swipeDirection(0, 0)).toBeNull();
  });

  it("ignores mostly vertical swipes, which are scrolls", () => {
    expect(swipeDirection(-80, 300)).toBeNull();
    expect(swipeDirection(80, -80)).toBeNull();
    // Sideways must be at least 1.5 times the vertical travel.
    expect(swipeDirection(-90, 61)).toBeNull();
    expect(swipeDirection(-90, 60)).toBe("next");
  });
});
