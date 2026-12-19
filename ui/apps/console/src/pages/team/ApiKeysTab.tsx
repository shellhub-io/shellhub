import {
  ChevronRightIcon,
  KeyIcon,
  PencilSquareIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Button, IconButton } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { paginatedQueryOptions } from "@/api/pagination";
import { apiKeyList, apiKeyListQueryKey, type ApiKey } from "@/client";
import ApiKeyList from "@/components/common/ApiKeyList";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import { type Column } from "@/components/common/DataTable";
import ObjectName from "@/components/common/ObjectName";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useDeleteApiKey } from "@/hooks/useApiKeyRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import { usePagedList } from "@/hooks/usePagedList";
import { useRowAction } from "@/hooks/useRowAction";
import { useApiKeySshIdentities } from "@/hooks/useSSHIdentityRequests";
import { useTableSort } from "@/hooks/useTableSort";
import { formatExpiry, formatDateShort } from "@/utils/date";
import { PER_PAGE } from "@/utils/pagination";
import { ExpiredBadge, RoleBadge } from "./constants";
import EditKeyModal from "./EditKeyModal";
import GenerateKeyModal from "./GenerateKeyModal";
import { isExpired } from "./helpers";
import KeySshAccessModal from "./KeySshAccessModal";

type SortField = "name" | "created_at" | "expires_in";

function SSHAccessCell({
  name,
  enabled,
  onManage,
}: {
  name: string;
  enabled: boolean;
  onManage: () => void;
}) {
  const { identities, isLoading } = useApiKeySshIdentities(name, enabled);

  if (!enabled) {
    return <span className="text-xs text-text-muted">&mdash;</span>;
  }

  if (isLoading) {
    return (
      <span className="inline-block w-20 h-6 rounded-md bg-surface animate-pulse" />
    );
  }

  const held = identities.length;

  return (
    <button
      type="button"
      onClick={onManage}
      aria-label={`Manage SSH access for ${name}`}
      className={cn(
        "group inline-flex items-center gap-1.5 pl-2 pr-1.5 py-1 rounded-md text-xs font-medium border transition-colors",
        held > 0
          ? "bg-primary/10 text-primary border-primary/20 hover:bg-primary/15"
          : "bg-card text-text-muted border-border border-dashed hover:text-text-secondary hover:border-border-light",
      )}
    >
      <KeyIcon className="w-3 h-3 shrink-0" strokeWidth={2} />
      {held === 0 ? "Not set up" : held === 1 ? "1 key" : `${held} keys`}
      <ChevronRightIcon
        className="w-3 h-3 shrink-0 opacity-30 group-hover:opacity-70 transition-opacity"
        strokeWidth={2}
      />
    </button>
  );
}

type ApiKeyListParams = {
  page: number;
};

const API_KEY_LIST_DEFAULTS: ApiKeyListParams = { page: 1 };

/**
 * The API keys tab of the team page. Its URL state is prefixed, since the page carries more than
 * one paginated list.
 */
function ApiKeysTab() {
  const { sortBy, orderBy, handleSort } = useTableSort<SortField>({
    defaultField: "created_at",
    onSortChange: () => setPage(1),
  });
  const {
    params,
    setPage,
    rows: apiKeys,
    totalCount,
    totalPages,
    isLoading,
    isPlaceholderData,
    error,
  } = usePagedList({
    prefix: "key",
    defaults: API_KEY_LIST_DEFAULTS,
    query: ({ page }: ApiKeyListParams) =>
      paginatedQueryOptions(apiKeyList, apiKeyListQueryKey, {
        query: { page, per_page: PER_PAGE, sort_by: sortBy, order_by: orderBy },
      }),
  });
  const page = params.page;

  const deleteKeyMutation = useDeleteApiKey();
  const deleteKey = useRowAction({
    item: "API key",
    run: (key: ApiKey) =>
      deleteKeyMutation.mutateAsync({ path: { key: key.name } }),
  });
  const canManageIdentities = useHasPermission("SSHIdentityManage");
  const [generateOpen, setGenerateOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<ApiKey | null>(null);
  const [sshTarget, setSshTarget] = useState<ApiKey | null>(null);

  const columns: Column<ApiKey>[] = [
    {
      key: "name",
      header: "Name",
      sortable: true,
      render: (key) => {
        const expired = isExpired(key.expires_in);
        return (
          <div className="flex items-center gap-2">
            <span
              className="text-sm font-medium text-text-primary truncate max-w-[220px]"
              title={key.name}
            >
              {key.name}
            </span>
            {expired && <ExpiredBadge />}
          </div>
        );
      },
    },
    {
      key: "role",
      header: "Role",
      render: (key) => <RoleBadge role={key.role} />,
    },
    {
      key: "ssh",
      header: "SSH access",
      render: (key) => (
        <SSHAccessCell
          name={key.name}
          enabled={canManageIdentities}
          onManage={() => setSshTarget(key)}
        />
      ),
    },
    {
      key: "created_at",
      header: "Created",
      sortable: true,
      render: (key) => (
        <span className="text-xs text-text-secondary whitespace-nowrap">
          {formatDateShort(key.created_at)}
        </span>
      ),
    },
    {
      key: "expires_in",
      header: "Expires",
      sortable: true,
      render: (key) => {
        const expired = isExpired(key.expires_in);
        return (
          <span
            className={cn(
              "text-xs whitespace-nowrap",
              expired ? "text-accent-red" : "text-text-secondary",
            )}
          >
            {formatExpiry(key.expires_in)}
          </span>
        );
      },
    },
    {
      key: "actions",
      header: "Actions",
      headerClassName: "text-right",
      render: (key) => (
        <div className="flex items-center justify-end gap-1">
          <RestrictedAction permission="APIKeyUpdate">
            <IconButton
              variant="primary"
              title="Edit"
              aria-label="Edit API key"
              onClick={() => setEditTarget(key)}
            >
              <PencilSquareIcon className="w-4 h-4" />
            </IconButton>
          </RestrictedAction>
          <RestrictedAction permission="APIKeyDelete">
            <IconButton
              variant="danger"
              title="Delete"
              aria-label="Delete API key"
              onClick={() => deleteKey.open(key)}
            >
              <TrashIcon className="w-4 h-4" />
            </IconButton>
          </RestrictedAction>
        </div>
      ),
    },
  ];

  return (
    <div className="animate-fade-in">
      <ApiKeyList
        columns={columns}
        keys={apiKeys}
        totalCount={totalCount}
        isExpired={(key) => isExpired(key.expires_in)}
        error={error}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage="Loading API keys..."
        emptyTitle="No API keys yet"
        emptyHint="Generate a key to access the ShellHub API"
        page={page}
        totalPages={totalPages}
        onPageChange={setPage}
        sortField={sortBy}
        sortOrder={orderBy}
        onSort={handleSort}
        action={
          <RestrictedAction permission="APIKeyCreate">
            <Button
              onClick={() => setGenerateOpen(true)}
              icon={<KeyIcon className="w-4 h-4" strokeWidth={2} />}
            >
              Generate Key
            </Button>
          </RestrictedAction>
        }
      />

      <KeySshAccessModal
        open={!!sshTarget}
        apiKey={sshTarget}
        onClose={() => setSshTarget(null)}
      />

      <GenerateKeyModal
        open={generateOpen}
        onClose={() => setGenerateOpen(false)}
      />
      <EditKeyModal
        open={!!editTarget}
        onClose={() => setEditTarget(null)}
        apiKey={editTarget}
      />
      <ConfirmDialog
        open={!!deleteKey.target}
        onClose={deleteKey.close}
        onConfirm={deleteKey.confirm}
        icon={<TrashIcon />}
        title="Delete API key"
        description={
          <>
            Integrations using <ObjectName>{deleteKey.target?.name}</ObjectName>{" "}
            stop working on their next request.
          </>
        }
        confirmLabel="Delete key"
        errorMessage={deleteKey.error}
      />
    </div>
  );
}

export default ApiKeysTab;
