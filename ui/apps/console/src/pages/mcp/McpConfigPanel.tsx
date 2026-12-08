import { useState } from "react";
import { ArrowTopRightOnSquareIcon } from "@heroicons/react/24/outline";
import CopyButton from "@/components/common/CopyButton";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useSshEndpoint } from "@/hooks/useSshEndpoint";
import { DEFAULT_SSH_PORT } from "@/utils/sshid";
import { LABEL } from "@/utils/styles";
import { MCP_CLIENTS, KEY_PLACEHOLDER } from "./mcpClients";

type McpSshSetup = { name: string; login: string };

function sshHostEntry(
  alias: string,
  keyFile: string,
  endpoint: { host: string; port: number },
): string {
  return [
    `Host ${alias}`,
    `  HostName ${endpoint.host}`,
    ...(endpoint.port === DEFAULT_SSH_PORT ? [] : [`  Port ${endpoint.port}`]),
    `  IdentityFile ~/.ssh/${keyFile}`,
    "  IdentitiesOnly yes",
  ].join("\n");
}

function mcpUrl(): string {
  return `${window.location.origin}/mcp`;
}

function CodeBlock({ filename, value }: { filename: string; value: string }) {
  return (
    <div className="bg-card border border-border rounded-lg overflow-hidden">
      <div className="flex items-center justify-between px-3 py-2 border-b border-border">
        <span className="text-2xs font-mono text-text-secondary">
          {filename}
        </span>
        <CopyButton text={value} size="sm" showLabel />
      </div>
      <pre className="px-3 py-3 text-xs font-mono leading-relaxed text-text-primary overflow-auto whitespace-pre m-0 select-all">
        {value}
      </pre>
    </div>
  );
}

function SshSetup({ name, login }: McpSshSetup) {
  const endpoint = useSshEndpoint();
  const { namespace } = useCurrentNamespace();
  const alias = `shellhub-${name}`;

  return (
    <div className="mt-6 space-y-3.5">
      <p className="text-xs text-text-muted leading-relaxed">
        Save the private half of the key you pasted as{" "}
        <code className="font-mono text-text-secondary">~/.ssh/{name}</code>{" "}
        on the machine the AI client runs on, and add this entry. The client
        runs commands with plain ssh, as this connection.
      </p>
      <CodeBlock
        filename="~/.ssh/config"
        value={sshHostEntry(alias, name, endpoint)}
      />
      <CodeBlock
        filename="Terminal"
        value={`ssh ${login}@${namespace?.name ?? "<namespace>"}.<device>@${alias}`}
      />
    </div>
  );
}

/**
 * Renders the connection details for an MCP key across the supported clients.
 * A horizontal tab strip selects the client; the snippets below update to that
 * client's CLI command and/or config file. When `apiKey` is omitted the
 * snippets use a placeholder, since the key is only returned once at creation.
 * With `ssh`, it adds the SSH host entry a connection that runs commands signs in through.
 */
function McpConfigPanel({
  apiKey,
  ssh,
}: {
  apiKey?: string;
  ssh?: McpSshSetup;
}) {
  const [clientKey, setClientKey] = useState(MCP_CLIENTS[0].key);
  const client = MCP_CLIENTS.find((c) => c.key === clientKey) ?? MCP_CLIENTS[0];

  const hasKey = !!apiKey;
  const key = apiKey ?? KEY_PLACEHOLDER;
  const url = mcpUrl();

  const config = client.config?.(url, key);
  const command = client.command?.(url, key);
  const deepLink = hasKey ? client.deepLink?.(url, key) : undefined;

  return (
    <div>
      <span className={LABEL}>Server URL</span>
      <div className="flex items-center gap-3 bg-card border border-border rounded-lg px-3.5 py-2.5">
        <span className="flex-1 text-sm font-mono text-text-primary truncate select-all">
          {url}
        </span>
        <span className="text-2xs text-text-muted whitespace-nowrap">
          auth via{" "}
          <code className="font-mono text-text-secondary">X-Api-Key</code>
        </span>
        <CopyButton text={url} size="md" />
      </div>

      <div className="flex gap-1 mt-5 border-b border-border overflow-x-auto">
        {MCP_CLIENTS.map((c) => {
          const active = c.key === client.key;
          return (
            <button
              key={c.key}
              type="button"
              onClick={() => setClientKey(c.key)}
              className={`px-3 py-2.5 -mb-px text-xs font-medium whitespace-nowrap border-b-2 transition-colors ${
                active
                  ? "text-text-primary border-primary"
                  : "text-text-muted border-transparent hover:text-text-secondary"
              }`}
            >
              {c.label}
            </button>
          );
        })}
      </div>

      {client.hint && (
        <p className="text-xs text-text-muted leading-relaxed mt-4 mb-3">
          {client.hint}
        </p>
      )}

      <div className="space-y-3.5">
        {deepLink && (
          <a
            href={deepLink}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-2 px-4 py-2 bg-primary hover:bg-primary-600 text-white rounded-lg text-sm font-semibold transition-all"
          >
            Add to {client.label}
          </a>
        )}

        {command && (
          <CodeBlock
            filename={client.commandLabel ?? "Terminal"}
            value={command}
          />
        )}

        {client.configFile && config && (
          <CodeBlock filename={client.configFile} value={config} />
        )}
      </div>

      {client.docsUrl && (
        <div className="flex mt-4">
          <a
            href={client.docsUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="ml-auto inline-flex items-center gap-1.5 text-xs text-text-muted hover:text-text-primary transition-colors"
          >
            {client.label} MCP docs
            <ArrowTopRightOnSquareIcon className="w-3 h-3" />
          </a>
        </div>
      )}

      {ssh && <SshSetup {...ssh} />}
    </div>
  );
}

export default McpConfigPanel;
