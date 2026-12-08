import type { Method } from "@/pages/install/methods";

/** The options the add-device page puts on the agent install command. */
export interface AgentInstallOptions {
  origin: string;
  method: Method;
  credential?: { name: string; value: string };
  hostname?: string;
  identity?: string;
  keepaliveInterval?: number;
}

function quote(value: string): string {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

/**
 * Builds the `curl … | sh` command that installs the agent. Every variable value is single
 * quoted.
 */
export function buildAgentInstallCommand(options: AgentInstallOptions): string {
  const env: string[] = [];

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

  return ["curl -sSf", `${options.origin}/install.sh`, "|", ...env, "sh"].join(
    " ",
  );
}
