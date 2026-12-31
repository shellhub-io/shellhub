import {
  LinkIcon,
  PencilSquareIcon,
  SparklesIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { Link } from "react-router-dom";
import type { ApiKey } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import PageLoader from "@/components/common/PageLoader";
import AskDialog from "@/components/friendly/AskDialog";
import ConfirmAction from "@/components/friendly/ConfirmAction";
import Expiry from "@/components/friendly/Expiry";
import RowActions from "@/components/friendly/RowActions";
import { useDeleteApiKey } from "@/hooks/useApiKeyRequests";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { useRowAction } from "@/hooks/useRowAction";
import { MCP_CLIENTS } from "@/pages/mcp/mcpClients";
import { mcpReach } from "@/pages/mcp/mcpReach";
import {
  useConnectionCommands,
  useMcpConnections,
  type ConnectionView,
} from "@/pages/mcp/useMcpConnections";
import { isExpired } from "@/pages/team/helpers";
import KeySshAccessModal from "@/pages/team/KeySshAccessModal";
import { formatDateShort } from "@/utils/date";
import AgentPicker from "./AgentPicker";
import ConnectAgent from "./ConnectAgent";
import EditAgentDialog from "./EditAgentDialog";

const CAN: Record<string, string> = {
  administrator: "Sees and manages devices",
  operator: "Sees devices and accepts new ones",
};

function Name({ agent }: { agent: ApiKey }) {
  return (
    <div className="flex items-center gap-3">
      <span
        aria-hidden="true"
        className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary"
      >
        <SparklesIcon className="size-5" />
      </span>
      <div className="min-w-0">
        <p className="break-all font-semibold text-text-primary">
          {agent.name}
        </p>
        <p className="text-sm text-text-muted">
          Added {formatDateShort(agent.created_at)}
        </p>
      </div>
    </div>
  );
}

function Can({ role }: { role: string }) {
  return (
    <span className="text-text-secondary">
      {CAN[role] ?? "Sees devices and sessions"}
    </span>
  );
}

function RunsOn({
  view,
  onKeys,
}: {
  view: ConnectionView;
  onKeys: () => void;
}) {
  const { keys, keysKnown, runs, known } = useConnectionCommands(view);
  const reach = mcpReach(view.connection, view.policies, runs);

  if (reach.kind === "no-commands")
    return (
      <span className="text-text-muted">
        {view.commandsAvailable && !known ? "Unknown" : "Runs no commands"}
      </span>
    );

  return (
    <div>
      {!view.policiesKnown ? (
        <p className="text-text-muted">Unknown</p>
      ) : reach.kind === "none" ? (
        <p data-stuck className="text-text-secondary">
          Nowhere yet.{" "}
          <Link to="/access-policies" className="friendly-link">
            Add a policy
          </Link>
        </p>
      ) : (
        <p className="break-words text-text-secondary first-letter:uppercase">
          {reach.summary}
        </p>
      )}
      {keysKnown && (
        <button
          type="button"
          className="friendly-link text-sm"
          aria-label={`SSH keys of ${view.connection.name}`}
          onClick={onKeys}
        >
          {keys === 0
            ? "No SSH key yet"
            : `${keys} SSH key${keys === 1 ? "" : "s"}`}
        </button>
      )}
    </div>
  );
}

function ConnectAgain({
  agent,
  onClose,
}: {
  agent: ApiKey;
  onClose: () => void;
}) {
  const [clientKey, setClientKey] = useState<string | null>(MCP_CLIENTS[0].key);

  return (
    <AskDialog
      wide
      title={`Connect ${agent.name}`}
      onClose={onClose}
      actions={
        <button type="button" className="friendly-button" onClick={onClose}>
          Close
        </button>
      }
    >
      <p className="mb-4">
        Its key was shown when you added it, so put it in yourself. If you lost
        it, add the agent again and remove this one.
      </p>
      <AgentPicker value={clientKey} onChange={setClientKey} />
      <div className="mt-5">
        <ConnectAgent
          client={MCP_CLIENTS.find(({ key }) => key === clientKey)}
        />
      </div>
    </AskDialog>
  );
}

/**
 * The AI agents of the namespace as a table: what each may do, where its access policies let it run
 * commands, and when it expires. One that expired, or that no policy lets run anywhere, stands out.
 * Below desktop width the same rows stack. What the caller's role may not see reads as unknown.
 */
export default function AiAgents() {
  const isDesktop = useIsDesktop();
  const { connections, isLoading, error, policiesError, context } =
    useMcpConnections();
  const deletion = useDeleteApiKey();
  const remove = useRowAction({
    item: "AI agent",
    verb: "remove",
    run: (agent: ApiKey) => deletion.mutateAsync({ path: { key: agent.name } }),
  });
  const [connecting, setConnecting] = useState<ApiKey | null>(null);
  const [editing, setEditing] = useState<ApiKey | null>(null);
  const [keysOf, setKeysOf] = useState<ApiKey | null>(null);

  const runsOn = (agent: ApiKey) => (
    <RunsOn
      view={{ connection: agent, ...context }}
      onKeys={() => setKeysOf(agent)}
    />
  );
  const actions = (agent: ApiKey) => (
    <RowActions
      actions={[
        {
          label: "Connect",
          name: agent.name,
          icon: <LinkIcon />,
          onSelect: () => setConnecting(agent),
        },
        {
          label: "Edit",
          name: agent.name,
          icon: <PencilSquareIcon />,
          onSelect: () => setEditing(agent),
          permission: "APIKeyUpdate",
        },
        {
          label: "Remove",
          name: agent.name,
          icon: <TrashIcon />,
          onSelect: () => remove.open(agent),
          permission: "APIKeyDelete",
          danger: true,
        },
      ]}
    />
  );
  const tint = (agent: ApiKey) =>
    isExpired(agent.expires_in)
      ? "bg-[rgb(var(--f-sun-bg))]"
      : "has-[[data-stuck]]:bg-[rgb(var(--f-sun-bg))]";

  const columns: Column<ApiKey>[] = [
    {
      key: "name",
      header: "Name",
      headerClassName: "w-[28%]",
      render: (agent) => <Name agent={agent} />,
    },
    {
      key: "can",
      header: "Can do",
      render: ({ role }) => <Can role={role} />,
    },
    { key: "runs-on", header: "Runs commands on", render: runsOn },
    {
      key: "expires_in",
      header: "Expires",
      render: ({ expires_in }) => <Expiry at={expires_in} />,
    },
    {
      key: "actions",
      header: "",
      render: (agent) => (
        <div className="friendly-actions flex justify-end">
          {actions(agent)}
        </div>
      ),
    },
  ];

  if (isLoading) return <PageLoader label="Loading the AI agents" />;
  if (error) return <ApiErrorCallout error={error} />;

  return (
    <>
      {connections.length === 0 ? (
        <div className="mx-auto max-w-sm py-14 text-center">
          <p className="text-lg font-semibold text-text-primary">
            No AI agents yet
          </p>
          <p className="mt-1 text-pretty text-text-secondary">
            Add Claude Code, Codex or another one, and ask it about your
            devices.
          </p>
        </div>
      ) : isDesktop ? (
        <DataTable
          label="AI agents"
          columns={columns}
          data={connections}
          rowKey={(agent) => agent.name}
          rowClassName={tint}
        />
      ) : (
        <ul
          aria-label="AI agents"
          className="friendly-rows -mx-3 border-t border-border"
        >
          {connections.map((agent) => (
            <li key={agent.name} className={cn("px-3 py-4", tint(agent))}>
              <Name agent={agent} />
              <dl className="mt-3 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-sm">
                <dt className="text-text-muted">Can do</dt>
                <dd>
                  <Can role={agent.role} />
                </dd>
                <dt className="text-text-muted">Runs on</dt>
                <dd>{runsOn(agent)}</dd>
                <dt className="text-text-muted">Expires</dt>
                <dd>
                  <Expiry at={agent.expires_in} />
                </dd>
              </dl>
              <div className="friendly-actions -ml-2 mt-2">
                {actions(agent)}
              </div>
            </li>
          ))}
        </ul>
      )}
      {policiesError && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          Could not load the access policies, so where each agent runs commands
          is unknown.
        </p>
      )}

      {connecting && (
        <ConnectAgain agent={connecting} onClose={() => setConnecting(null)} />
      )}
      {editing && (
        <EditAgentDialog agent={editing} onClose={() => setEditing(null)} />
      )}
      {remove.target && (
        <ConfirmAction
          title={`Remove ${remove.target.name}?`}
          label="Remove"
          tone="bad"
          action={remove}
        >
          It stops working on its next request.
        </ConfirmAction>
      )}
      <KeySshAccessModal
        open={!!keysOf}
        apiKey={keysOf}
        onClose={() => setKeysOf(null)}
      />
    </>
  );
}
