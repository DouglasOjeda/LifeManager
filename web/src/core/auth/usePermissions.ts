import { useMe } from "./api";

/**
 * What the logged in user may do, from their household role. Use it to hide
 * add and edit buttons for viewers. This is only UX: the API enforces roles.
 */
export function usePermissions() {
  const role = useMe().data?.household.role;
  return { canWrite: role === "owner" || role === "editor" };
}
