import type { Session } from "@/client";

/**
 * What was at the other end of a session: a person, an AI client acting for one, or an automation
 * holding an API key.
 */
export type SessionOrigin = "person" | "ai" | "automation";

/**
 * Tells who opened a session apart. Only an AI client states an intent, so having one, or a client's
 * name, is what makes it AI. It is undefined for a session with no principal, in a legacy
 * namespace. A script or an assistant that uses a person's own key reads as that person, since
 * nothing in the session says otherwise.
 */
export function sessionOrigin({
  principal,
  client_name,
  intent,
}: Session): SessionOrigin | undefined {
  if (client_name || intent) return "ai";
  if (!principal) return undefined;
  return principal.kind === "api-key" ? "automation" : "person";
}
