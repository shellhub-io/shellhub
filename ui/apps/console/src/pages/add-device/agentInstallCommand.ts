import type { Method } from "@/pages/install/methods";

const MAX_PROXY_LENGTH = 2048;
const MAX_NO_PROXY_LENGTH = 1024;
const MAX_NO_PROXY_ENTRY_LENGTH = 253;
const PROXY_SCHEMES = ["http:", "https:", "socks5:", "socks5h:"];
const PROXY_CREDENTIALS =
  /^(?:[A-Za-z0-9\-._~!$&'()*+,;=:@]|%[0-9A-Fa-f]{2})*$/;

/** The options the add-device page puts on the agent install command. */
export interface AgentInstallOptions {
  origin: string;
  method: Method;
  credential?: { name: string; value: string };
  hostname?: string;
  identity?: string;
  keepaliveInterval?: number;
  proxy?: string;
  noProxy?: string;
}

function quote(value: string): string {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

/**
 * Builds the `curl … | sh` command that installs the agent. Every variable value is single
 * quoted. With a proxy, `curl -x` covers the download of install.sh, and HTTPS_PROXY, HTTP_PROXY
 * and NO_PROXY on the `sh` side cover what install.sh downloads and the agent it installs. A
 * bypass list without a proxy is left out.
 */
export function buildAgentInstallCommand(options: AgentInstallOptions): string {
  const proxy = options.proxy?.trim();
  const noProxy = proxy ? options.noProxy?.trim() : undefined;

  const curl = ["curl -sSf"];
  const env: string[] = [];

  if (proxy) {
    curl.push(`-x ${quote(proxy)}`);
    env.push(`HTTPS_PROXY=${quote(proxy)}`, `HTTP_PROXY=${quote(proxy)}`);

    if (noProxy) {
      curl.push(`--noproxy ${quote(noProxy)}`);
      env.push(`NO_PROXY=${quote(noProxy)}`);
    }
  }

  curl.push(`${options.origin}/install.sh`);

  if (options.method !== "auto")
    env.push(`INSTALL_METHOD=${quote(options.method)}`);
  if (options.credential)
    env.push(`${options.credential.name}=${quote(options.credential.value)}`);
  if (options.hostname?.trim())
    env.push(`PREFERRED_HOSTNAME=${quote(options.hostname.trim())}`);
  if (options.identity?.trim())
    env.push(`PREFERRED_IDENTITY=${quote(options.identity.trim())}`);
  if (options.keepaliveInterval)
    env.push(`KEEPALIVE_INTERVAL=${quote(String(options.keepaliveInterval))}`);

  return [...curl, "|", ...env, "sh"].join(" ");
}

/**
 * Returns why a proxy URL cannot work, or an empty string when it can or is empty. A proxy must
 * parse as a URL with an http://, https://, socks5:// or socks5h:// scheme and a host, in at
 * most 2048 characters, with no whitespace and no #. Its user and password may hold only the
 * characters the agent's URL parser accepts, with a / and any other character percent-encoded.
 */
export function proxyUrlError(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return "";

  if (/\s/.test(trimmed))
    return "Proxy URL must not have spaces or line breaks";

  if (trimmed.length > MAX_PROXY_LENGTH)
    return `Proxy URL must be at most ${MAX_PROXY_LENGTH} characters`;

  const afterScheme = trimmed.split("://").slice(1).join("://");
  const credentials = afterScheme.slice(0, afterScheme.lastIndexOf("@") + 1);
  if (!PROXY_CREDENTIALS.test(credentials))
    return "Percent-encode special characters in the user or password, such as / as %2F and % as %25";

  let url: URL;
  try {
    url = new URL(trimmed);
  } catch {
    return "Enter a URL that starts with http://, https://, socks5:// or socks5h://";
  }

  if (!PROXY_SCHEMES.includes(url.protocol) || !url.hostname)
    return "Enter a URL that starts with http://, https://, socks5:// or socks5h://";

  if (trimmed.includes("#")) return "Proxy URL must not have a #";

  return "";
}

/**
 * Returns why a bypass list cannot work, or an empty string when it can or is empty. The list
 * holds comma-separated entries of at most 253 characters with no whitespace, in at most 1024
 * characters and with no #.
 */
export function noProxyError(value: string): string {
  const trimmed = value.trim();
  if (!trimmed) return "";

  if (trimmed.length > MAX_NO_PROXY_LENGTH)
    return `The list must be at most ${MAX_NO_PROXY_LENGTH} characters`;

  const entries = trimmed.split(",");
  if (entries.some((entry) => /\s/.test(entry)))
    return "Separate entries with commas, without spaces";

  if (trimmed.includes("#")) return "The list must not have a #";

  if (entries.some((entry) => entry.length > MAX_NO_PROXY_ENTRY_LENGTH))
    return `Each entry must be at most ${MAX_NO_PROXY_ENTRY_LENGTH} characters`;

  return "";
}
