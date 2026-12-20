import { Icon } from "@/app/icons";
import type { ModuleDefinition } from "@/app/modules";
import { BudgetHomePage } from "./BudgetHomePage";
import { BudgetLayout } from "./BudgetLayout";
import { PlanPage } from "./plan/PlanPage";
import { ExpenseDetailPage } from "./transactions/ExpenseDetailPage";
import { ExpenseListPage } from "./transactions/ExpenseListPage";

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
        {
          index: true,
          element: <BudgetHomePage />,
          handle: { title: "Budget" },
        },
        {
          path: "expenses",
          handle: { title: "Expenses" },
          children: [
            // Temporary list until 025's drill down replaces it.
            { index: true, element: <ExpenseListPage /> },
            {
              path: ":id",
              element: <ExpenseDetailPage />,
              handle: { title: "Expense" },
            },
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
  nav: [
    { label: "Overview", path: "/budget" },
    { label: "Expenses", path: "/budget/expenses" },
  ],
  enabled: true,
};
