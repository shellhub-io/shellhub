import type { AccessPolicy, ApiKey } from "@/client";
import { tagSelectorEntry, tagSelectorLabel } from "@/utils/tagSelector";

/**
 * Where a connection runs commands, in words. `none` is a connection that runs commands, by
 * {@link runsCommands}, that no allow policy reaches, so every session it opens is refused;
 * `no-commands` is one that does not run commands at all.
 */
export type McpReach =
  | { kind: "no-commands" }
  | { kind: "none" }
  | { kind: "grants"; summary: string };

function describeDevices(policy: AccessPolicy): string {
  if (policy.filter.all) return "any device";
  const tags = policy.filter.tags.map((t) => tagSelectorLabel(tagSelectorEntry(t)));
  return `devices tagged ${tags.join(", ")}`;
}

function describeLogins(policy: AccessPolicy): string {
  if (policy.logins.includes("*")) return "any login";
  return policy.logins.join(", ");
}

function mcpGrants(
  connection: ApiKey,
  policies: AccessPolicy[],
): AccessPolicy[] {
  return policies.filter(
    (p) =>
      p.action === "allow" &&
      p.subject.type === "api-key" &&
      p.subject.value === connection.id,
  );
}

/**
 * Summarizes what a connection reaches through its grants, given whether it runs commands, which
 * {@link runsCommands} decides.
 */
export function mcpReach(
  connection: ApiKey,
  policies: AccessPolicy[],
  runsCommands: boolean,
): McpReach {
  if (!runsCommands) return { kind: "no-commands" };

  const grants = mcpGrants(connection, policies);
  if (grants.length === 0) return { kind: "none" };

  return {
    kind: "grants",
    summary: grants
      .map((p) => `${describeDevices(p)} as ${describeLogins(p)}`)
      .join("; "),
  };
}

/**
 * Whether a connection runs commands: it does once a policy allows it, before its AI client has
 * asked for an SSH key, and once it holds one. Its role plays no part.
 */
export function runsCommands(
  connection: ApiKey,
  policies: AccessPolicy[],
  sshKeys: number,
): boolean {
  return mcpGrants(connection, policies).length > 0 || sshKeys > 0;
}
