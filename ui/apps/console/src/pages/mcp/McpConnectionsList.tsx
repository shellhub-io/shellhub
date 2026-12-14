import { useState } from "react";
import { Link } from "react-router-dom";
import {
  TrashIcon,
  EllipsisVerticalIcon,
  CodeBracketIcon,
  SparklesIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown, IconButton } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useSSHIdentities } from "@/hooks/useSSHIdentityRequests";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  apiKeyDeleteMutation,
  apiKeyList,
  apiKeyListQueryKey,
  type ApiKey,
} from "@/client";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import DataTable, { type Column } from "@/components/common/DataTable";
import Modal from "@/components/common/Modal";
import RestrictedAction from "@/components/common/RestrictedAction";
import ObjectName from "@/components/common/ObjectName";
import { ExpiredBadge } from "../team/constants";
import { isExpired } from "../team/helpers";
import { formatDateShort, formatExpiry } from "@/utils/date";
import { mcpReach, type McpReach } from "./mcpReach";
import McpConfigPanel from "./McpConfigPanel";
import { describeAbilities } from "./connectionAbilities";

function RunsOnCell({ reach }: { reach: McpReach | null }) {
  if (!reach || reach.kind === "no-commands") {
    return <span className="text-xs text-text-muted">&mdash;</span>;
  }

  if (reach.kind === "none") {
    return (
      <span className="text-xs text-accent-yellow">
        Nowhere yet.{" "}
        <Link
          to="/access-policies"
          className="font-medium text-primary hover:underline"
        >
          Add a policy
        </Link>
      </span>
    );
  }

  return (
    <span
      title={reach.summary}
      className="inline-block max-w-xs truncate align-middle text-xs text-text-secondary first-letter:uppercase"
    >
      {reach.summary}
    </span>
  );
}

/**
 * Every MCP-typed API key as a table: what it can do, where its access policies let it run
 * commands, and its dates. A row's menu shows each client's configuration with a placeholder,
 * since the key is returned only once, when the connection is registered, and deletes it.
 */
function McpConnectionsList({ onRegister }: { onRegister: () => void }) {
  const { data, isLoading } = useQuery(
    paginatedQueryOptions(apiKeyList, apiKeyListQueryKey, {
      query: { page: 1, per_page: 100, type: "mcp" },
    }),
  );
  const connections = data?.data ?? [];
  const {
    policies,
    isLoading: policiesLoading,
    error: policiesError,
  } = useAccessPolicies();
  const legacy = useNamespaceLegacy();
  const { identities } = useSSHIdentities();
  const runsCommands = (connection: ApiKey) =>
    identities.some(
      (identity) =>
        identity.principal_type === "api-key" &&
        identity.principal_id === connection.id,
    );
  const invalidateKeys = useInvalidateByIds("apiKeyList");
  const deleteKey = useMutation({
    ...apiKeyDeleteMutation(),
    onSuccess: invalidateKeys,
  });
  const [setupOpen, setSetupOpen] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<ApiKey | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const policiesKnown = legacy === false && !policiesLoading && !policiesError;

  const closeDelete = () => {
    setDeleteError(null);
    setDeleteTarget(null);
  };

  const confirmDelete = async () => {
    if (!deleteTarget) return;
    setDeleteError(null);
    try {
      await deleteKey.mutateAsync({ path: { key: deleteTarget.name } });
      closeDelete();
    } catch (err) {
      setDeleteError(
        err instanceof Error ? err.message : "Failed to delete connection.",
      );
    }
  };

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
        <span className="text-xs text-text-secondary">
          {describeAbilities(connection.role, runsCommands(connection), legacy)}
        </span>
      ),
    },
    {
      key: "runs-on",
      header: "Runs commands on",
      render: (connection) => (
        <RunsOnCell
          reach={
            policiesKnown
              ? mcpReach(connection, policies, runsCommands(connection))
              : null
          }
        />
      ),
    },
    {
      key: "created_at",
      header: "Created",
      render: (connection) => (
        <span className="text-xs text-text-secondary">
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
            "text-xs",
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
                onSelect={() => setSetupOpen(true)}
                className="gap-2.5 px-3 py-2"
              >
                <CodeBracketIcon className="w-4 h-4" />
                Setup
              </Dropdown.Item>
              <RestrictedAction permission="APIKeyDelete">
                <Dropdown.Item
                  label="Delete"
                  variant="danger"
                  onSelect={() => setDeleteTarget(connection)}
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
        open={setupOpen}
        onClose={() => setSetupOpen(false)}
        icon={<SparklesIcon />}
        title="Set up an AI client"
        description="The key was shown once, when the connection was registered. Lost it? Register a new connection and delete the old one."
        size="lg"
      >
        <McpConfigPanel />
      </Modal>

      <ConfirmDialog
        open={!!deleteTarget}
        onClose={closeDelete}
        onConfirm={confirmDelete}
        icon={<TrashIcon />}
        title="Delete MCP Connection"
        description={
          <>
            AI clients using <ObjectName>{deleteTarget?.name}</ObjectName> stop
            working on their next request.
          </>
        }
        confirmLabel="Delete"
      >
        {deleteError && (
          <p className="text-xs text-accent-red">{deleteError}</p>
        )}
      </ConfirmDialog>
    </div>
  );
}

export default McpConnectionsList;
