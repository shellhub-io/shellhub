import type { AccessPolicy, ApiKey } from "@/client";

/**
 * Where a connection runs commands, in words. `none` is a connection with an SSH identity that no
 * policy reaches, so every session it opens is refused; `no-commands` is one with no SSH identity,
 * which cannot open a session at all.
 */
export type McpReach =
  | { kind: "no-commands" }
  | { kind: "none" }
  | { kind: "grants"; summary: string };

function describeDevices(policy: AccessPolicy): string {
  if (policy.filter.all) return "any device";
  return `devices tagged ${policy.filter.tags.map((t) => t.name).join(", ")}`;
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
 * Summarizes what a connection reaches through its grants. A connection runs commands only when it
 * holds an SSH identity, whatever its role.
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
