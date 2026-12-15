import type { ReactNode } from "react";
import type { RouteObject } from "react-router";
import { assetsModule } from "@/modules/assets/module";
import { budgetModule } from "@/modules/budget/module";
import { investmentsModule } from "@/modules/investments/module";

/**
 * Everything the shell needs to know about a module. The shell builds the
 * navigation and routes from this list, so adding a module is: write its
 * folder under src/modules, then add one line to `modules` below.
 */
export interface ModuleDefinition {
  /** Stable id, for example "budget". */
  id: string;
  /** Display name, for example "Budget". */
  name: string;
  /** Small inline SVG, drawn with currentColor. */
  icon: ReactNode;
  /** Where the module lives, for example "/budget". */
  basePath: string;
  /** Routes mounted under basePath. Use `index: true` for the landing page. */
  routes: RouteObject[];
  /** Sub navigation inside the module. Paths are absolute. */
  nav: { label: string; path: string }[];
  /** Disabled modules show greyed out as "Coming soon" and mount no routes. */
  enabled: boolean;
}

export const modules: ModuleDefinition[] = [
  budgetModule,
  investmentsModule,
  assetsModule,
];
