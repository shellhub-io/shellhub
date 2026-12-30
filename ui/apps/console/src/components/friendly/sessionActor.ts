import type { Session } from "@/client";
import type { usePrincipalName } from "@/hooks/usePrincipalName";

/**
 * Who opened a session, as the subject of a sentence. In a legacy namespace, whose sessions carry
 * no principal, that is the login on the device.
 */
export function sessionActor(
  { principal, username }: Session,
  principalName: ReturnType<typeof usePrincipalName>,
): string {
  if (!principal) return username;
  return (
    principalName(principal) ??
    (principal.kind === "api-key" ? "An API key" : "Someone")
  );
}
