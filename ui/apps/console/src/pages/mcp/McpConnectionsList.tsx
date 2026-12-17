import { useState } from "react";
import { Link } from "react-router-dom";
import {
  TrashIcon,
  EllipsisVerticalIcon,
  CodeBracketIcon,
  KeyIcon,
  SparklesIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown, IconButton } from "@shellhub/design-system/primitives";
import { useQuery } from "@tanstack/react-query";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useApiKeySshIdentities } from "@/hooks/useSSHIdentityRequests";
import { useRowAction } from "@/hooks/useRowAction";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useCommandsAvailable } from "@/hooks/useNamespaceLegacy";
import { useDeleteApiKey } from "@/hooks/useApiKeyRequests";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  apiKeyList,
  apiKeyListQueryKey,
  type AccessPolicy,
  type ApiKey,
} from "@/client";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import DataTable, { type Column } from "@/components/common/DataTable";
import Modal from "@/components/common/Modal";
import RestrictedAction from "@/components/common/RestrictedAction";
import ObjectName from "@/components/common/ObjectName";
import { formatDateShort, formatExpiry } from "@/utils/date";
import { ExpiredBadge } from "../team/constants";
import { isExpired } from "../team/helpers";
import KeySshAccessModal from "../team/KeySshAccessModal";
import { mcpReach, runsCommands } from "./mcpReach";
import McpConfigPanel from "./McpConfigPanel";
import { describeAbilities } from "./connectionAbilities";

type ConnectionView = {
  connection: ApiKey;
  policies: AccessPolicy[];
  commandsAvailable: boolean;
  policiesKnown: boolean;
};

function useConnectionCommands({
  connection,
  policies,
  commandsAvailable,
  policiesKnown,
}: ConnectionView) {
  const listsKeys = useHasPermission("SSHIdentityManage");
  const { identities, isLoading, error } = useApiKeySshIdentities(
    connection.name,
    commandsAvailable && listsKeys,
  );
  const keys = identities.length;
  const keysKnown = listsKeys && !isLoading && !error;

  return {
    keys,
    keysKnown,
    runs: commandsAvailable && runsCommands(connection, policies, keys),
    known: policiesKnown && keysKnown,
  };
}

function sshKeyCount(keys: number) {
  if (keys === 0) return "no SSH key yet";

  return keys === 1 ? "1 SSH key" : `${keys} SSH keys`;
}

function CanCell(view: ConnectionView) {
  const { runs, known } = useConnectionCommands(view);
  const unknown = view.commandsAvailable && !runs && !known;

  return (
    <span className="text-xs text-text-secondary">
      {describeAbilities(view.connection.role, runs)}
      {unknown && (
        <span className="text-text-muted"> · runs commands: unknown</span>
      )}
    </span>
  );
}

function RunsOnCell(view: ConnectionView) {
  const { keys, keysKnown, runs } = useConnectionCommands(view);
  const keyCount = keysKnown ? ` · ${sshKeyCount(keys)}` : "";
  const reach = view.policiesKnown
    ? mcpReach(view.connection, view.policies, runs)
    : null;

  if (!reach || reach.kind === "no-commands") {
    return <span className="text-xs text-text-muted">&mdash;</span>;
  }

  if (reach.kind === "none") {
    return (
      <span className="text-xs text-accent-yellow">
        Nowhere yet{keyCount}.{" "}
        <Link
          to="/access-policies"
          className="font-medium text-primary hover:underline"
        >
          Add a policy
        </Link>
      </span>
    );
  }

  const summary = `${reach.summary}${keyCount}`;

  return (
    <span
      title={summary}
      className="inline-block max-w-xs truncate align-middle text-xs text-text-secondary first-letter:uppercase"
    >
      {summary}
    </span>
  );
}

function SetupPanel(view: ConnectionView) {
  const { runs } = useConnectionCommands(view);

  return <McpConfigPanel runsCommands={runs} />;
}

/**
 * Every MCP-typed API key as a table: what it can do, where its access policies let it run
 * commands and how many SSH keys it holds, and its dates. A row's menu shows each client's
 * configuration with a placeholder for the key, shows and revokes its SSH keys, and deletes it.
 */
function McpConnectionsList({ onRegister }: { onRegister: () => void }) {
  const { data, isLoading } = useQuery(
    paginatedQueryOptions(apiKeyList, apiKeyListQueryKey, {
      query: { page: 1, per_page: 100, type: "mcp" },
    }),
  );
  const connections = data?.data ?? [];
  const listsPolicies = useHasPermission("AccessPolicyManage");
  const {
    policies,
    isLoading: policiesLoading,
    error: policiesError,
  } = useAccessPolicies({ enabled: listsPolicies });
  const commandsAvailable = useCommandsAvailable();
  const deleteKey = useDeleteApiKey();
  const deleteConnection = useRowAction({
    item: "connection",
    run: (connection: ApiKey) =>
      deleteKey.mutateAsync({ path: { key: connection.name } }),
  });
  const [setupTarget, setSetupTarget] = useState<ApiKey | null>(null);
  const [sshTarget, setSshTarget] = useState<ApiKey | null>(null);

  const policiesKnown =
    listsPolicies && commandsAvailable && !policiesLoading && !policiesError;

  const rowContext = { policies, commandsAvailable, policiesKnown };

  const columns: Column<ApiKey>[] = [
    {
      key: "name",
      header: "Name",
      render: (connection) => (
        <div className="flex items-center gap-2">
          <span className="text-sm font-medium text-text-primary">
            {connection.name}
          </span>
          {isExpired(connection.expires_in) && <ExpiredBadge />}
        </div>
      ),
    },
    {
      key: "can",
      header: "Can",
      render: (connection) => (
        <CanCell connection={connection} {...rowContext} />
      ),
    },
    {
      key: "runs-on",
      header: "Runs commands on",
      render: (connection) => (
        <RunsOnCell connection={connection} {...rowContext} />
      ),
    },
    {
      key: "created_at",
      header: "Created",
      render: (connection) => (
        <span className="text-xs text-text-secondary whitespace-nowrap">
          {formatDateShort(connection.created_at)}
        </span>
      ),
    },
    {
      key: "expires_in",
      header: "Expires",
      render: (connection) => (
        <span
          className={cn(
            "text-xs whitespace-nowrap",
            isExpired(connection.expires_in)
              ? "text-accent-red"
              : "text-text-secondary",
          )}
        >
          {formatExpiry(connection.expires_in)}
        </span>
      ),
    },
    {
      key: "actions",
      header: "",
      headerClassName: "w-16",
      render: (connection) => (
        <div className="flex justify-end">
          <Dropdown portal placement="bottom-end">
            <Dropdown.Trigger>
              <IconButton
                variant="ghost"
                aria-label={`Actions for ${connection.name}`}
              >
                <EllipsisVerticalIcon className="w-4 h-4" />
              </IconButton>
            </Dropdown.Trigger>

            <Dropdown.Panel className="w-40 py-1">
              <Dropdown.Item
                label="Setup"
                onSelect={() => setSetupTarget(connection)}
                className="gap-2.5 px-3 py-2"
              >
                <CodeBracketIcon className="w-4 h-4" />
                Setup
              </Dropdown.Item>
              <RestrictedAction permission="SSHIdentityManage">
                <Dropdown.Item
                  label="SSH access"
                  onSelect={() => setSshTarget(connection)}
                  className="gap-2.5 px-3 py-2"
                >
                  <KeyIcon className="w-4 h-4" />
                  SSH access
                </Dropdown.Item>
              </RestrictedAction>
              <RestrictedAction permission="APIKeyDelete">
                <Dropdown.Item
                  label="Delete"
                  variant="danger"
                  onSelect={() => deleteConnection.open(connection)}
                  className="gap-2.5 px-3 py-2"
                >
                  <TrashIcon className="w-4 h-4" />
                  Delete
                </Dropdown.Item>
              </RestrictedAction>
            </Dropdown.Panel>
          </Dropdown>
        </div>
      ),
    },
  ];

  return (
    <div className="animate-fade-in">
      <DataTable
        columns={columns}
        data={connections}
        rowKey={(connection) => connection.name}
        isLoading={isLoading}
        loadingMessage="Loading connections..."
        rowClassName={(connection) =>
          isExpired(connection.expires_in)
            ? "bg-accent-red/[0.03] border-l-2 border-l-accent-red/50"
            : "border-l-2 border-l-transparent"
        }
        emptyState={
          <div className="text-center">
            <p className="text-sm text-text-secondary">No connections yet</p>
            <p className="text-xs text-text-muted mt-1">
              Each AI client gets its own connection and key.
            </p>
            <RestrictedAction permission="APIKeyCreate">
              <button
                type="button"
                onClick={onRegister}
                className="mt-4 text-sm font-medium text-primary hover:underline"
              >
                Register a connection
              </button>
            </RestrictedAction>
          </div>
        }
      />

      {policiesError && (
        <p className="mt-3 text-xs text-accent-red">
          Access policies failed to load, so where each connection runs commands
          is unknown.
        </p>
      )}

      <Modal
        open={!!setupTarget}
        onClose={() => setSetupTarget(null)}
        icon={<SparklesIcon />}
        title="Set up an AI client"
        description="The key was shown once, when the connection was registered. Lost it? Register a new connection and delete the old one."
        size="lg"
      >
        {setupTarget && (
          <SetupPanel connection={setupTarget} {...rowContext} />
        )}
      </Modal>

      {sshTarget && (
        <KeySshAccessModal
          open
          apiKey={sshTarget}
          onClose={() => setSshTarget(null)}
        />
      )}

      <ConfirmDialog
        open={!!deleteConnection.target}
        onClose={deleteConnection.close}
        onConfirm={() => void deleteConnection.confirm()}
        icon={<TrashIcon />}
        title="Delete MCP Connection"
        description={
          <>
            AI clients using{" "}
            <ObjectName>{deleteConnection.target?.name}</ObjectName> stop
            working on their next request.
          </>
        }
        confirmLabel="Delete"
      >
        {deleteConnection.error && (
          <p className="text-xs text-accent-red">{deleteConnection.error}</p>
        )}
      </ConfirmDialog>
    </div>
  );
}

export default McpConnectionsList;
