import {
  KeyIcon,
  PencilSquareIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { paginatedQueryOptions } from "@/api/pagination";
import { apiKeyList, apiKeyListQueryKey, type ApiKey } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import PageLoader from "@/components/common/PageLoader";
import Pagination from "@/components/common/Pagination";
import ConfirmAction from "@/components/friendly/ConfirmAction";
import Expiry from "@/components/friendly/Expiry";
import RoleSummary from "@/components/friendly/RoleSummary";
import RowActions from "@/components/friendly/RowActions";
import { useDeleteApiKey } from "@/hooks/useApiKeyRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { usePagedList } from "@/hooks/usePagedList";
import { useRowAction } from "@/hooks/useRowAction";
import { useApiKeySshIdentities } from "@/hooks/useSSHIdentityRequests";
import { useTableSort } from "@/hooks/useTableSort";
import { isExpired } from "@/pages/team/helpers";
import KeySshAccessModal from "@/pages/team/KeySshAccessModal";
import { formatDateShort } from "@/utils/date";
import { PER_PAGE } from "@/utils/pagination";
import EditKeyDialog from "./EditKeyDialog";

type SortField = "name" | "created_at" | "expires_in";
type KeyListParams = { page: number };

const DEFAULTS: KeyListParams = { page: 1 };

function Name({ apiKey }: { apiKey: ApiKey }) {
  return (
    <div className="flex items-center gap-3">
      <span
        aria-hidden="true"
        className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/10 text-primary"
      >
        <KeyIcon className="size-5" />
      </span>
      <div className="min-w-0">
        <p className="break-all font-semibold text-text-primary">
          {apiKey.name}
        </p>
        <p className="text-sm text-text-muted">
          Created {formatDateShort(apiKey.created_at)}
        </p>
      </div>
    </div>
  );
}

function DeviceAccess({
  name,
  onManage,
}: {
  name: string;
  onManage: () => void;
}) {
  const allowed = useHasPermission("SSHIdentityManage");
  const { identities, isLoading, error } = useApiKeySshIdentities(
    name,
    allowed,
  );
  if (!allowed || error)
    return <span className="text-text-muted">&mdash;</span>;
  if (isLoading) return null;

  const held = identities.length;
  const action = held === 0 ? "Set up" : "Manage";
  return (
    <div className="whitespace-nowrap">
      <p className="text-text-secondary">
        {held === 0 ? "No access" : `${held} SSH key${held === 1 ? "" : "s"}`}
      </p>
      <button
        type="button"
        className="friendly-link text-sm"
        aria-label={`${action} device access of ${name}`}
        onClick={onManage}
      >
        {action}
      </button>
    </div>
  );
}

/**
 * The API keys of the namespace as a table, with what each lets a program do, whether it can reach
 * devices, and when it expires; an expired one stands out. Below desktop width the same rows stack.
 * MCP connections are left to the AI agents tab. Its page in the URL is prefixed, since the team page has other lists.
 */
export default function ApiKeys() {
  const isDesktop = useIsDesktop();
  const { sortBy, orderBy, handleSort } = useTableSort<SortField>({
    defaultField: "created_at",
    onSortChange: () => setPage(1),
  });
  const {
    params,
    setPage,
    rows: keys,
    totalPages,
    isLoading,
    isPlaceholderData,
    error,
  } = usePagedList({
    prefix: "key",
    defaults: DEFAULTS,
    query: ({ page }: KeyListParams) =>
      paginatedQueryOptions(apiKeyList, apiKeyListQueryKey, {
        query: {
          page,
          per_page: PER_PAGE,
          sort_by: sortBy,
          order_by: orderBy,
          type: "api",
        },
      }),
  });
  const deletion = useDeleteApiKey();
  const remove = useRowAction({
    item: "API key",
    run: (key: ApiKey) => deletion.mutateAsync({ path: { key: key.name } }),
  });
  const [editing, setEditing] = useState<ApiKey | null>(null);
  const [connecting, setConnecting] = useState<ApiKey | null>(null);

  const access = (key: ApiKey) => (
    <DeviceAccess name={key.name} onManage={() => setConnecting(key)} />
  );
  const actions = (key: ApiKey) => (
    <RowActions
      actions={[
        {
          label: "Edit",
          name: key.name,
          icon: <PencilSquareIcon />,
          onSelect: () => setEditing(key),
          permission: "APIKeyUpdate",
        },
        {
          label: "Delete",
          name: key.name,
          icon: <TrashIcon />,
          onSelect: () => remove.open(key),
          permission: "APIKeyDelete",
          danger: true,
        },
      ]}
    />
  );
  const tint = (key: ApiKey) =>
    isExpired(key.expires_in) ? "bg-[rgb(var(--f-sun-bg))]" : undefined;

  const columns: Column<ApiKey>[] = [
    {
      key: "name",
      header: "Name",
      headerClassName: "w-[28%]",
      sortable: true,
      render: (key) => <Name apiKey={key} />,
    },
    {
      key: "role",
      header: "Role",
      render: ({ role }) => <RoleSummary role={role} />,
    },
    { key: "access", header: "Device access", render: access },
    {
      key: "expires_in",
      header: "Expires",
      sortable: true,
      render: ({ expires_in }) => <Expiry at={expires_in} />,
    },
    {
      key: "actions",
      header: "",
      render: (key) => (
        <div className="friendly-actions flex justify-end">{actions(key)}</div>
      ),
    },
  ];

  const empty = (
    <div className="mx-auto max-w-sm text-center">
      <p className="text-lg font-semibold text-text-primary">No API keys yet</p>
      <p className="mt-1 text-pretty text-text-secondary">
        Create one when a script or a tool needs to use this namespace.
      </p>
    </div>
  );

  if (isLoading) return <PageLoader label="Loading the API keys" />;

  return (
    <>
      <ApiErrorCallout error={error} />
      {error ? null : keys.length === 0 ? (
        <div className="py-14">{empty}</div>
      ) : isDesktop ? (
        <DataTable
          label="API keys"
          columns={columns}
          data={keys}
          rowKey={(key) => key.name}
          rowClassName={tint}
          isPlaceholderData={isPlaceholderData}
          page={params.page}
          totalPages={totalPages}
          onPageChange={setPage}
          sortField={sortBy}
          sortOrder={orderBy}
          onSort={handleSort}
        />
      ) : (
        <>
          <ul
            aria-label="API keys"
            className="friendly-rows -mx-3 border-t border-border"
          >
            {keys.map((key) => (
              <li key={key.name} className={cn("px-3 py-4", tint(key))}>
                <div className="flex items-start gap-2">
                  <div className="min-w-0 flex-1">
                    <Name apiKey={key} />
                  </div>
                  <div className="friendly-actions">{actions(key)}</div>
                </div>
                <div className="mt-2">
                  <RoleSummary role={key.role} />
                </div>
                <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-sm">
                  <dt className="text-text-muted">Device access</dt>
                  <dd>{access(key)}</dd>
                  <dt className="text-text-muted">Expires</dt>
                  <dd>
                    <Expiry at={key.expires_in} />
                  </dd>
                </dl>
              </li>
            ))}
          </ul>
          <Pagination
            page={params.page}
            totalPages={totalPages}
            onPageChange={setPage}
          />
        </>
      )}

      {editing && (
        <EditKeyDialog apiKey={editing} onClose={() => setEditing(null)} />
      )}
      {remove.target && (
        <ConfirmAction
          title={`Delete ${remove.target.name}?`}
          label="Delete"
          tone="bad"
          action={remove}
        >
          Whatever uses this key stops working on its next request.
        </ConfirmAction>
      )}
      <KeySshAccessModal
        open={!!connecting}
        apiKey={connecting}
        onClose={() => setConnecting(null)}
      />
    </>
  );
}
