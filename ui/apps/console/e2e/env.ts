/**
 * The value of the environment variable name. Throws when it is unset or empty, because `stack up`
 * and ui/scripts/e2e.sh set these variables and a spec cannot run without them.
 */
export function requireEnv(name: string): string {
  const value = process.env[name];
  if (!value) {
    throw new Error(`${name} is not set, run 'stack up' first`);
  }

  return value;
}

/**
 * The administrator the stack seeds, with the namespace it owns. Every spec shares it, so a test
 * that changes or locks an account creates its own user.
 */
export const adminUser = {
  username: requireEnv("E2E_ADMIN_USER"),
  password: requireEnv("E2E_ADMIN_PASSWORD"),
  namespace: requireEnv("E2E_ADMIN_NAMESPACE"),
};

/**
 * The stack's base account lockout in milliseconds, the longest a first lockout lasts.
 */
export const accountLockoutBaseMs = Number(
  requireEnv("E2E_ACCOUNT_LOCKOUT_BASE_MS"),
);

/**
 * The edition of the stack under test, from E2E_EDITION. Community when unset.
 */
export const edition = (process.env.E2E_EDITION ?? "community") as
  | "community"
  | "enterprise"
  | "cloud";

/**
 * True when the stack under test is the community edition.
 */
export const isCommunity = edition === "community";
/**
 * True when the stack under test is the enterprise edition.
 */
export const isEnterprise = edition === "enterprise";
/**
 * True when the stack under test is the cloud edition.
 */
export const isCloud = edition === "cloud";
/**
 * True when the stack under test is enterprise or cloud, the editions with the paid features.
 */
export const isEnterpriseOrCloud = edition !== "community";

/**
 * The details to pass to a describe or a test that changes state every namespace sees, such as the
 * license or the authentication settings. The tag puts it in the instance-wide project, which runs
 * after every namespaced test, one test at a time.
 */
export const instanceWide = { tag: "@instance-wide" };
