import {
  type ExecFileSyncOptionsWithStringEncoding,
  execFileSync,
} from "node:child_process";
import { randomUUID } from "node:crypto";
import type { AssignableRole } from "@/pages/team/helpers";
import { requireEnv } from "./env";

const stackName = requireEnv("E2E_COMPOSE_PROJECT");
const agentImage = requireEnv("E2E_AGENT_IMAGE");

function compose(
  args: string[],
  options: Omit<ExecFileSyncOptionsWithStringEncoding, "encoding"> = {},
) {
  return execFileSync("docker", ["compose", "-p", stackName, ...args], {
    stdio: ["pipe", "pipe", "pipe"],
    timeout: 30_000,
    ...options,
    encoding: "utf-8",
  });
}

/**
 * Runs args in service of the stack with input as stdin and returns the trimmed output. Throws when
 * the command fails, takes more than 30 seconds, or writes more than 1 MiB.
 */
export function composeExec(service: string, args: string[], input?: string) {
  return compose(["exec", "-T", service, ...args], { input }).trim();
}

/**
 * The whole log of service in the stack, without prefixes. Throws when compose fails, takes more
 * than 30 seconds, or writes more than 64 MiB.
 */
export function composeLogs(service: string) {
  return compose(["logs", "--no-log-prefix", service], {
    maxBuffer: 64 * 1024 * 1024,
  });
}

/**
 * Starts a detached container from the agent image on the server's network, with args as docker run
 * options and command as its command, and returns the container id. It carries the labels of the
 * stack's other containers. Throws when the server is not running, and when compose or docker fails
 * or takes more than 30 seconds.
 */
export function runInServer(args: string[], command: string[] = []) {
  const server = compose(["ps", "-q", "server"]).trim();
  if (!server) throw new Error(`expected a running server in ${stackName}`);
  return execFileSync(
    "docker",
    [
      "run",
      "--detach",
      `--label=com.docker.compose.project=${stackName}`,
      "--label=com.docker.compose.service=agent",
      `--label=io.shellhub.e2e.run=${stackName}`,
      `--network=container:${server}`,
      ...args,
      agentImage,
      ...command,
    ],
    { encoding: "utf-8", stdio: ["pipe", "pipe", "pipe"], timeout: 30_000 },
  ).trim();
}

/**
 * What a device presents to join a namespace: the tenant, or a provisioning key, which wins when
 * set.
 */
export type NamespaceCredential = { tenant: string; provisioningKey?: string };

function credentialEnv({ tenant, provisioningKey }: NamespaceCredential) {
  return provisioningKey
    ? `--env=SHELLHUB_PROVISIONING_KEY=${provisioningKey}`
    : `--env=SHELLHUB_TENANT_ID=${tenant}`;
}

/**
 * Starts an agent that joins the namespace of credential as hostname and returns its container id.
 * Throws as runInServer does. The device shows up once the agent connects.
 */
export function startAgent(credential: NamespaceCredential, hostname: string) {
  return runInServer([
    "--env=SHELLHUB_SERVER_ADDRESS=http://localhost",
    credentialEnv(credential),
    `--env=SHELLHUB_PREFERRED_HOSTNAME=${hostname}`,
    `--env=SHELLHUB_PREFERRED_IDENTITY=${hostname}`,
    "--env=SHELLHUB_PRIVATE_KEY=/tmp/shellhub.key",
    "--env=SHELLHUB_KEEPALIVE_INTERVAL=1",
  ]);
}

function serverAdmin(...args: string[]) {
  return composeExec("server", ["/server", "admin", ...args]);
}

function sql(
  query: string,
  vars: Record<string, string>,
  flags: string[] = [],
) {
  // eslint-disable-next-line e2e/no-data-store-exec -- no API or admin command removes the license or reopens setup, so the helpers below reach the rows
  return composeExec(
    "postgres",
    [
      "sh",
      "-c",
      'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 "$@"',
      "psql",
      ...flags,
      ...Object.entries(vars).flatMap(([name, value]) => [
        "-v",
        `${name}=${value}`,
      ]),
    ],
    query,
  );
}

/**
 * The password of every user the e2e helpers create.
 */
export const password = "e2e-password";

/**
 * An eight-character random id, for names that must not collide between specs on the shared stack.
 */
export const buildShortId = () => randomUUID().slice(0, 8);

/**
 * A random address at e2e.test that starts with prefix.
 */
export const buildRandomEmail = (prefix: string) =>
  `${prefix}-${buildShortId()}@e2e.test`;

/**
 * A random username and email that start with prefix and share one id.
 */
export function buildUserIdentity(prefix: string) {
  const id = buildShortId();
  return { username: `e2e-${prefix}-${id}`, email: `${prefix}-${id}@e2e.test` };
}

/**
 * Creates a user through the admin CLI with a random identity built from prefix and the shared
 * password, and returns its username and email. admin makes it an instance administrator. Throws as
 * composeExec does.
 */
export function createUser(prefix: string, { admin = false } = {}) {
  const user = buildUserIdentity(prefix);
  serverAdmin(
    "user",
    "create",
    user.username,
    password,
    user.email,
    ...(admin ? ["--admin"] : []),
  );
  return user;
}

/**
 * How createNamespace builds a namespace. legacy builds it the way older releases stored it.
 */
export type NamespaceOptions = {
  legacy?: boolean;
};

/**
 * Writes a namespace owned by owner the way older releases stored it, through the stack tool, for
 * the tests of data that came from an upgrade. Throws when E2E_STACK_BIN, E2E_STACK_NAME or
 * E2E_STACK_DIR is unset, and when the tool fails or takes more than 60 seconds.
 */
export function createLegacyNamespace(
  owner: string,
  name: string,
  tenant: string,
) {
  execFileSync(
    requireEnv("E2E_STACK_BIN"),
    [
      "legacy-namespace",
      "--name",
      requireEnv("E2E_STACK_NAME"),
      owner,
      name,
      tenant,
    ],
    {
      cwd: requireEnv("E2E_STACK_DIR"),
      encoding: "utf-8",
      stdio: ["pipe", "pipe", "pipe"],
      timeout: 60_000,
    },
  );
}

/**
 * Creates the namespace name with tenant, owned by owner, through the admin CLI, or as a legacy
 * namespace when legacy is set. Throws as composeExec or
 * createLegacyNamespace does.
 */
export function createNamespace(
  owner: string,
  name: string,
  tenant: string,
  { legacy = false }: NamespaceOptions = {},
) {
  if (legacy) {
    createLegacyNamespace(owner, name, tenant);
    return;
  }
  serverAdmin("namespace", "create", name, owner, tenant);
}

/**
 * Adds username to namespace with role through the admin CLI, without an invitation. Throws as
 * composeExec does.
 */
export function addMember(
  username: string,
  namespace: string,
  role: AssignableRole,
) {
  serverAdmin("namespace", "member", "add", username, namespace, role);
}

/**
 * Deletes every installed license, so the instance has none. Throws when psql fails or takes more
 * than 30 seconds, and unless the database reports at least one row deleted.
 */
export function deleteLicenses() {
  const out = sql("DELETE FROM licenses;", {});
  if (!out.startsWith("DELETE ") || out === "DELETE 0") {
    throw new Error(`expected to delete the installed license, got "${out}"`);
  }
}

function evictCachedSystem() {
  // eslint-disable-next-line e2e/no-data-store-exec -- the server caches the system row, so a direct change to it shows only after the entry is gone
  composeExec("redis", ["valkey-cli", "DEL", "system"]);
}

/**
 * Opens the first-run setup of the instance again and evicts the cached system entry, so the server
 * offers setup on the next request. Throws when psql fails or takes more than 30 seconds, unless
 * exactly one closed setup was reopened, and when the eviction fails, after the row has changed.
 */
export function reopenSetup() {
  const out = sql(
    "UPDATE systems SET setup = false WHERE setup AND instance_tenant_id IS NULL;",
    {},
  );
  if (out !== "UPDATE 1") {
    throw new Error(`expected to reopen the instance's setup, got "${out}"`);
  }
  evictCachedSystem();
}

/**
 * Closes the first-run setup of the instance and evicts the cached system entry, undoing
 * reopenSetup. Throws when psql fails or takes more than 30 seconds, unless exactly one row
 * changed, and when the eviction fails, after the row has changed.
 */
export function closeSetup() {
  const out = sql(
    "UPDATE systems SET setup = true, instance_tenant_id = NULL;",
    {},
  );
  if (out !== "UPDATE 1") {
    throw new Error(`expected to close the instance's setup, got "${out}"`);
  }
  evictCachedSystem();
}

/**
 * Sets the maximum number of devices in namespace through the admin CLI. Throws as composeExec does.
 */
export function limitNamespaceDevices(namespace: string, maxDevices: number) {
  serverAdmin("namespace", "limit", namespace, String(maxDevices));
}
