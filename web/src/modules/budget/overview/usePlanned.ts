import { usePlanYears } from "../plan/api";

/**
 * Whether `year` has a plan at all. With none, the month screens show
 * actuals only and offer to set one up. While the answer is loading it is
 * undefined; if it cannot load, the screens act as if there is a plan.
 */
export function useYearHasPlan(year: number): boolean | undefined {
  const years = usePlanYears();
  if (years.isError) return true;
  return years.data?.includes(year);
}
