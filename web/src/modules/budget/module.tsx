import { Icon } from "@/app/icons";
import type { ModuleDefinition } from "@/app/modules";
import { BudgetHomePage } from "./BudgetHomePage";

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
    { index: true, element: <BudgetHomePage />, handle: { title: "Budget" } },
  ],
  nav: [{ label: "Overview", path: "/budget" }],
  enabled: true,
};
