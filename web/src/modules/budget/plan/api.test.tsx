import { act, renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { queryWrapper } from "@/test/queryWrapper";
import { apiError, jsonResponse, stubApi } from "@/test/renderApp";
import {
  planKeys,
  useSetPlanAmount,
  type Plan,
  type PlanCategory,
} from "./api";

const every = (cents: number) => Array.from({ length: 12 }, () => cents);

const coffee: PlanCategory = {
  id: "food-coffee",
  name: "Coffee",
  plan_period: "monthly",
  archived: false,
  months: every(5000),
  same_every_month: true,
  yearly_cents: null,
};

const plan: Plan = {
  year: 2027,
  totals: {
    expense_monthly_cents: every(5000),
    income_monthly_cents: every(0),
    yearly_items_cents: 0,
    yearly_income_cents: 0,
  },
  parents: [
    {
      id: "food",
      slug: "food",
      name: "Food",
      kind: "expense",
      monthly_cents: every(5000),
      categories: [coffee],
    },
  ],
};

const putKey = "PUT /budget/plans/2027/categories/food-coffee";

/** A response the test answers when it wants to. */
function deferred() {
  let resolve: (r: Response) => void = () => {};
  const promise = new Promise<Response>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

function setup() {
  const { queryClient, wrapper } = queryWrapper();
  // No query observes the plan, so invalidation does not refetch it and
  // the test sees exactly what the mutation left in the cache.
  queryClient.setQueryData(planKeys.year(2027), plan);
  const { result } = renderHook(() => useSetPlanAmount(2027), { wrapper });
  const cached = () => queryClient.getQueryData<Plan>(planKeys.year(2027));
  return { result, cached };
}

describe("useSetPlanAmount", () => {
  it("updates the cached plan and its totals before the server answers", async () => {
    const response = deferred();
    stubApi({ [putKey]: () => response.promise });
    const { result, cached } = setup();

    act(() => {
      result.current.mutate({
        categoryId: "food-coffee",
        body: { every_month: 7500 },
      });
    });

    await waitFor(() =>
      expect(cached()?.parents[0]?.categories[0]?.months).toEqual(every(7500)),
    );
    expect(cached()?.parents[0]?.monthly_cents).toEqual(every(7500));
    expect(cached()?.totals.expense_monthly_cents).toEqual(every(7500));

    response.resolve(
      jsonResponse(200, { ...coffee, months: every(7500) } as PlanCategory),
    );
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(cached()?.totals.expense_monthly_cents).toEqual(every(7500));
  });

  it("puts the subcategory back when the save fails", async () => {
    const response = deferred();
    stubApi({ [putKey]: () => response.promise });
    const { result, cached } = setup();

    act(() => {
      result.current.mutate({
        categoryId: "food-coffee",
        body: { months: [...every(5000).slice(0, 11), 20000] },
      });
    });
    await waitFor(() =>
      expect(cached()?.parents[0]?.categories[0]?.same_every_month).toBe(false),
    );

    response.resolve(apiError(500, "internal", "internal error"));
    await waitFor(() => expect(result.current.isError).toBe(true));

    expect(cached()?.parents[0]?.categories[0]).toEqual(coffee);
    expect(cached()?.parents[0]?.monthly_cents).toEqual(every(5000));
    expect(cached()?.totals.expense_monthly_cents).toEqual(every(5000));
  });

  it("sends saves one after another, so the last one typed wins", async () => {
    const first = deferred();
    const second = deferred();
    const responses = [first, second];
    const fetchMock = stubApi({
      [putKey]: () => responses.shift()?.promise ?? Promise.reject(),
    });
    const { result, cached } = setup();

    act(() => {
      result.current.mutate({
        categoryId: "food-coffee",
        body: { every_month: 6000 },
      });
      result.current.mutate({
        categoryId: "food-coffee",
        body: { every_month: 7000 },
      });
    });

    // Both show at once, but only the first request has gone out.
    await waitFor(() =>
      expect(cached()?.parents[0]?.categories[0]?.months).toEqual(every(7000)),
    );
    expect(fetchMock).toHaveBeenCalledTimes(1);

    first.resolve(jsonResponse(200, { ...coffee, months: every(6000) }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(2));
    expect(JSON.parse(String(fetchMock.mock.calls[1]?.[1]?.body))).toEqual({
      every_month: 7000,
    });

    second.resolve(jsonResponse(200, { ...coffee, months: every(7000) }));
    await waitFor(() => expect(result.current.isSuccess).toBe(true));
    expect(cached()?.parents[0]?.categories[0]?.months).toEqual(every(7000));
  });

  it("sends the body to the year and subcategory", async () => {
    const fetchMock = stubApi({
      [putKey]: () => jsonResponse(200, { ...coffee, months: every(0) }),
    });
    const { result } = setup();

    await act(() =>
      result.current.mutateAsync({
        categoryId: "food-coffee",
        body: { every_month: 0 },
      }),
    );

    const [url, init] = fetchMock.mock.calls[0] ?? [];
    expect(url).toBe("/api/v1/budget/plans/2027/categories/food-coffee");
    expect(init?.method).toBe("PUT");
    expect(JSON.parse(String(init?.body))).toEqual({ every_month: 0 });
  });
});
