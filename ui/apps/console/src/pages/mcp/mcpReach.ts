import type { AccessPolicy, ApiKey } from "@/client";

/**
 * Where a connection runs commands, in words. `none` is a connection allowed to run commands that
 * no policy reaches, so every session it opens is refused; `read-only` is one whose role cannot
 * run commands at all.
 */
export type McpReach =
  | { kind: "read-only" }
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

/** Summarizes what a connection reaches through its grants. */
export function mcpReach(
  connection: ApiKey,
  policies: AccessPolicy[],
): McpReach {
  if (connection.role === "observer") return { kind: "read-only" };

  const grants = mcpGrants(connection, policies);
  if (grants.length === 0) return { kind: "none" };

  return {
    kind: "grants",
    summary: grants
      .map((p) => `${describeDevices(p)} as ${describeLogins(p)}`)
      .join("; "),
  };
}
