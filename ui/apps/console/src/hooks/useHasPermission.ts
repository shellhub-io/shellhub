import { useAuthStore } from "../stores/authStore";
import { hasPermission, type Permission } from "../utils/permission";

/**
 * Whether the current role holds every permission given. Always true when `required` is
 * omitted, for a control open to every role; false for an empty list, as `hasPermission` denies it.
 * Gates what the UI offers; the server checks again, so this hides a control rather than
 * enforcing anything.
 */
export function useHasPermission(
  required?: Permission | readonly Permission[],
): boolean {
  const role = useAuthStore((s) => s.role);
  return !required || hasPermission(role, required);
}
