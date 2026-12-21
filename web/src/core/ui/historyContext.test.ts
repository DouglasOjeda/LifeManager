import { NavigationType } from "react-router";
import { describe, expect, it } from "vitest";
import { stepHistory, type HistoryEntries } from "./historyContext";

const start: HistoryEntries = { keys: ["a"], index: 0 };

describe("stepHistory", () => {
  it("adds an entry on push and moves to it", () => {
    expect(stepHistory(start, NavigationType.Push, "b")).toEqual({
      keys: ["a", "b"],
      index: 1,
    });
  });

  it("swaps the current entry on replace, so a redirect adds nothing", () => {
    const afterLogin = stepHistory(
      stepHistory(start, NavigationType.Replace, "login"),
      NavigationType.Replace,
      "detail",
    );
    expect(afterLogin).toEqual({ keys: ["detail"], index: 0 });
  });

  it("moves back and forward on pop", () => {
    const two = { keys: ["a", "b", "c"], index: 2 };
    expect(stepHistory(two, NavigationType.Pop, "a")).toEqual({
      keys: ["a", "b", "c"],
      index: 0,
    });
    expect(
      stepHistory({ ...two, index: 0 }, NavigationType.Pop, "b").index,
    ).toBe(1);
  });

  it("drops forward entries on a push after going back", () => {
    expect(
      stepHistory(
        { keys: ["a", "b", "c"], index: 0 },
        NavigationType.Push,
        "d",
      ),
    ).toEqual({ keys: ["a", "d"], index: 1 });
  });

  it("starts over on a pop to an entry it never saw", () => {
    expect(
      stepHistory({ keys: ["a", "b"], index: 1 }, NavigationType.Pop, "z"),
    ).toEqual({
      keys: ["z"],
      index: 0,
    });
  });
});
