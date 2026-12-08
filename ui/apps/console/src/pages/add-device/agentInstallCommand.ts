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

/** Builds the `curl … | sh` command that installs the agent. */
export function buildAgentInstallCommand(options: AgentInstallOptions): string {
  const env: string[] = [];

  if (options.method !== "auto") env.push(`INSTALL_METHOD=${options.method}`);
  if (options.credential)
    env.push(`${options.credential.name}=${options.credential.value}`);
  if (options.hostname?.trim())
    env.push(`PREFERRED_HOSTNAME=${options.hostname.trim()}`);
  if (options.identity?.trim())
    env.push(`PREFERRED_IDENTITY=${options.identity.trim()}`);
  if (options.keepaliveInterval)
    env.push(`KEEPALIVE_INTERVAL=${options.keepaliveInterval}`);

  return ["curl -sSf", `${options.origin}/install.sh`, "|", ...env, "sh"].join(
    " ",
  );
}
