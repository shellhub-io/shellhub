import CopyButton from "@/components/common/CopyButton";
import CommandLine from "@/components/friendly/CommandLine";
import { KEY_PLACEHOLDER, type McpClient } from "@/pages/mcp/mcpClients";

function Snippet({ text }: { text: string }) {
  return (
    <div className="relative rounded-xl bg-card">
      <pre className="whitespace-pre-wrap p-4 pr-14 [overflow-wrap:anywhere] font-mono text-sm text-text-primary">
        {text}
      </pre>
      <CopyButton text={text} className="absolute right-3 top-3 bg-surface" />
    </div>
  );
}

/**
 * How to point one AI client at ShellHub: a link that sets it up, its command or its config file,
 * whichever it has, and the server's address under them. Without client, for one we have no recipe
 * for, it gives the address and the key alone. Without apiKey a placeholder stands for the key and
 * the link is left out.
 */
export default function ConnectAgent({
  client,
  apiKey,
}: {
  client?: McpClient;
  apiKey?: string;
}) {
  const url = `${window.location.origin}/mcp`;
  const key = apiKey ?? KEY_PLACEHOLDER;
  const command = client?.command?.(url, key);
  const config = client?.config?.(url, key);
  const link = apiKey ? client?.deepLink?.(url, apiKey) : undefined;

  if (!client)
    return (
      <div className="grid gap-4">
        <div>
          <p className="mb-1.5 font-medium text-text-primary">MCP server</p>
          <CommandLine command={url} />
        </div>
        <div>
          <p className="mb-1.5 font-medium text-text-primary">
            Key, in the X-Api-Key header
          </p>
          <CommandLine command={key} />
        </div>
      </div>
    );

  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-3">
      {link && (
        <a
          href={link}
          target="_blank"
          rel="noopener noreferrer"
          className="friendly-button w-fit"
          data-tone="go"
        >
          Add to {client.label}
        </a>
      )}
      {command && (
        <>
          <p>
            Run this in a terminal{client.needs && `, with ${client.needs}`}.
          </p>
          <Snippet text={command} />
        </>
      )}
      {config && (
        <>
          <p>
            {link ? "Or add this to " : "Add this to "}
            <code className="text-sm text-text-primary">
              {client.configFile}
            </code>
            .
          </p>
          <Snippet text={config} />
        </>
      )}
      <p className="text-sm text-text-muted">
        MCP server: <span className="break-all">{url}</span>
        {client.docsUrl && (
          <>
            {" · "}
            <a
              href={client.docsUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="friendly-link"
            >
              {client.label} docs
            </a>
          </>
        )}
      </p>
    </div>
  );
}
