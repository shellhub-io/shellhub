import type { AssignableRole } from "../team/helpers";

const ABILITIES: Record<AssignableRole, string> = {
  observer: "Reads the fleet",
  operator: "Reads and runs commands",
  administrator: "Reads, runs commands and removes devices",
};

/**
 * The role a connection is minted with for what it may do: managing the fleet needs
 * administrator, running commands operator, and reading alone observer.
 */
export function connectionRole(run: boolean, manage: boolean): AssignableRole {
  if (manage) return "administrator";
  if (run) return "operator";
  return "observer";
}

/**
 * What a connection with this role can do, in words. In a legacy namespace no connection runs
 * commands whatever its role, so every one reads as read-only there.
 */
export function describeAbilities(
  role: string,
  legacy: boolean | undefined,
): string {
  if (legacy) return ABILITIES.observer;
  return ABILITIES[role as AssignableRole] ?? ABILITIES.observer;
}
