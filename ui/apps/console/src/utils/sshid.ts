/**
 * Builds the SSHID for a device, `<namespace>.<deviceName>@<host>`, with the host the console is
 * served from.
 */
export function buildSshid(namespace: string, deviceName: string): string {
  return `${namespace}.${deviceName}@${window.location.hostname}`;
}

/**
 * The parts of an SSHID: the namespace, the device (which may itself hold dots) and the server.
 * Returns null for a value without a server part, such as the bare device UID a caller falls back
 * to before the namespace name has loaded.
 */
export function parseSshid(
  sshid: string,
): { namespace: string; device: string; host: string } | null {
  const at = sshid.lastIndexOf("@");
  if (at < 0) return null;
  const target = sshid.slice(0, at);
  const dot = target.indexOf(".");
  return {
    namespace: dot < 0 ? "" : target.slice(0, dot),
    device: target.slice(dot + 1),
    host: sshid.slice(at + 1),
  };
}

/**
 * The port an SSH client assumes when none is given.
 */
export const DEFAULT_SSH_PORT = 22;

/**
 * The login a connection uses when the user leaves it empty.
 */
export const DEFAULT_LOGIN = "root";

/**
 * The ssh:// URL that hands a login on the SSHID's device to the user's own SSH client. The
 * userinfo is "login@namespace.device", percent-encoded because it carries an @. Returns null when
 * the SSHID has no server part to connect to.
 */
export function sshUrl(sshid: string, login: string): string | null {
  const parts = parseSshid(sshid);
  if (!parts) return null;
  const target = parts.namespace
    ? `${parts.namespace}.${parts.device}`
    : parts.device;
  return `ssh://${encodeURIComponent(`${login}@${target}`)}@${parts.host}`;
}

/**
 * The port option an `ssh` command needs for the endpoint, with its trailing space, or nothing
 * when the port is the default one.
 */
export function sshPortFlag(endpoint: { port: number }): string {
  return endpoint.port === DEFAULT_SSH_PORT ? "" : `-p ${endpoint.port} `;
}

/**
 * The docker command that lists the containers of a device through its SSH address, leaving the port out
 * when it is the default one. Its username is the one the server serves containers under, whoever the
 * person is.
 */
export function dockerCommand(
  namespace: string,
  device: string,
  endpoint: { host: string; port: number },
): string {
  const port = endpoint.port === DEFAULT_SSH_PORT ? "" : `:${endpoint.port}`;
  return `docker -H ssh://+docker@${namespace}.${device}@${endpoint.host}${port} ps`;
}

/**
 * The `ssh` command that opens a shell as login on a device, leaving the port out when it is the
 * default one.
 */
export function sshCommand(
  login: string,
  namespace: string,
  device: string,
  endpoint: { host: string; port: number },
): string {
  return `ssh ${sshPortFlag(endpoint)}${login}@${namespace}.${device}@${endpoint.host}`;
}
