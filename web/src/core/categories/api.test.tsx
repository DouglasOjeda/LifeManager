import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { seededTree } from "@/test/fixtures";
import { queryWrapper } from "@/test/queryWrapper";
import { jsonResponse, stubApi } from "@/test/renderApp";
import { useCategoryOptions } from "./api";

function treeWithArchivedCoffee() {
  const tree = seededTree();
  for (const parent of tree) {
    parent.children = parent.children.map((c) =>
      c.name === "Coffee" ? { ...c, archived: true } : c,
    );
  }
  return tree;
}

describe("useCategoryOptions", () => {
  it("flattens the tree into labelled subcategory options of one kind", async () => {
    const fetchMock = stubApi({
      "GET /categories": () => jsonResponse(200, { items: seededTree() }),
    });
    const { wrapper } = queryWrapper();

    const { result } = renderHook(
      () => useCategoryOptions({ kind: "income" }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.data).toBeDefined());
    expect(result.current.data).toEqual([
      {
        id: "income-paycheck",
        label: "Income › Paycheck",
        name: "Paycheck",
        parentId: "income",
        parentName: "Income",
        kind: "income",
        planPeriod: "monthly",
        archived: false,
      },
      expect.objectContaining({ label: "Income › Other Income" }),
    ]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("asks for archived subcategories only when told to", async () => {
    // The server leaves archived ones out unless include_archived=true.
    const withoutCoffee = seededTree().map((p) => ({
      ...p,
      children: p.children.filter((c) => c.name !== "Coffee"),
    }));
    stubApi({
      "GET /categories": () => jsonResponse(200, { items: withoutCoffee }),
      "GET /categories?include_archived=true": () =>
        jsonResponse(200, { items: treeWithArchivedCoffee() }),
    });
    const { wrapper } = queryWrapper();

    const active = renderHook(() => useCategoryOptions({ kind: "expense" }), {
      wrapper,
    });
    const all = renderHook(
      () => useCategoryOptions({ kind: "expense", includeArchived: true }),
      { wrapper },
    );

    await waitFor(() => expect(active.result.current.data).toBeDefined());
    await waitFor(() => expect(all.result.current.data).toBeDefined());
    const labels = (data: { label: string }[] | undefined) =>
      data?.map((o) => o.label) ?? [];
    expect(labels(active.result.current.data)).not.toContain("Food › Coffee");
    expect(
      all.result.current.data?.find((o) => o.label === "Food › Coffee"),
    ).toMatchObject({ archived: true });
  });

  it("shares one request between kinds", async () => {
    const fetchMock = stubApi({
      "GET /categories": () => jsonResponse(200, { items: seededTree() }),
    });
    const { wrapper } = queryWrapper();

    const { result } = renderHook(
      () => ({
        expense: useCategoryOptions({ kind: "expense" }),
        income: useCategoryOptions({ kind: "income" }),
      }),
      { wrapper },
    );

    await waitFor(() => expect(result.current.income.data).toBeDefined());
    expect(result.current.expense.data).toHaveLength(28);
    expect(result.current.income.data).toHaveLength(2);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
