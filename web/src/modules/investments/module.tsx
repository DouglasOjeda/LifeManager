import { Icon } from "@/app/icons";
import type { ModuleDefinition } from "@/app/modules";

export const investmentsModule: ModuleDefinition = {
  id: "investments",
  name: "Investments",
  icon: (
    <Icon>
      <path d="M3 3v18h18" />
      <path d="m7 15 4-4 3 3 5-6" />
    </Icon>
  ),
  basePath: "/investments",
  routes: [],
  nav: [],
  enabled: false,
};
