import { Icon } from "@/app/icons";
import type { ModuleDefinition } from "@/app/modules";
import { BudgetLayout } from "./BudgetLayout";
import {
  CategoryExpensesPage,
  DiscountsPage,
  IncomePage,
  ParentExpensesPage,
} from "./overview/ExpenseListPage";
import { MonthPage } from "./overview/MonthPage";
import { ParentPage } from "./overview/ParentPage";
import { YearPage } from "./overview/YearPage";
import { PlanPage } from "./plan/PlanPage";
import { ExpenseDetailPage } from "./transactions/ExpenseDetailPage";

export const budgetModule: ModuleDefinition = {
  id: "budget",
  name: "Budget",
  icon: (
    <Icon>
      <rect x="3" y="6" width="18" height="13" rx="2" />
      <path d="M3 10h18" />
      <path d="M16 15h2" />
      <path d="M6 6V5a2 2 0 0 1 2-2h8a2 2 0 0 1 2 2v1" />
    </Icon>
  ),
  basePath: "/budget",
  routes: [
    {
      // Every budget screen gets the + button and the quick add sheet.
      element: <BudgetLayout />,
      children: [
        // Drill down: month -> parent -> subcategory -> entry. Every screen
        // takes ?month=YYYY-MM (default this month).
        { index: true, element: <MonthPage /> },
        {
          // The param names matter: BudgetLayout reads them to preselect
          // in quick add.
          path: "c/:parentId",
          children: [
            { index: true, element: <ParentPage /> },
            { path: "all", element: <ParentExpensesPage /> },
            { path: ":categoryId", element: <CategoryExpensesPage /> },
          ],
        },
        {
          path: "discounts",
          element: <DiscountsPage />,
          handle: { title: "Discounts saved" },
        },
        {
          // Income has no parent screen; the month's Income line opens this.
          path: "income",
          element: <IncomePage />,
          handle: { title: "Income" },
        },
        {
          path: "expenses/:id",
          element: <ExpenseDetailPage />,
          handle: { title: "Expense" },
        },
        {
          path: "year",
          handle: { title: "Year" },
          children: [
            { index: true, element: <YearPage /> },
            { path: ":year", element: <YearPage /> },
          ],
        },
        {
          path: "plan",
          handle: { title: "Plan" },
          children: [
            { index: true, element: <PlanPage /> },
            { path: ":year", element: <PlanPage /> },
          ],
        },
      ],
    },
  ],
  nav: [{ label: "Overview", path: "/budget" }],
  enabled: true,
};
