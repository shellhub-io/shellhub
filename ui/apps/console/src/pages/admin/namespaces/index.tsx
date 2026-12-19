import {
  ServerStackIcon,
  PencilSquareIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { IconButton } from "@shellhub/design-system/primitives";
import { useState, type MouseEvent } from "react";
import { useNavigate } from "react-router-dom";
import type { Namespace } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import SearchField from "@/components/common/fields/SearchField";
import PageHeader from "@/components/common/PageHeader";
import { adminNavSectionTitle } from "@/components/layout/adminNav";
import { adminNamespacesQueryOptions } from "@/hooks/useAdminNamespaces";
import { usePagedList } from "@/hooks/usePagedList";
import { useAuthStore } from "@/stores/authStore";
import { formatDateShort } from "@/utils/date";
import { PER_PAGE } from "@/utils/pagination";
import DeleteNamespaceDialog from "./DeleteNamespaceDialog";
import EditNamespaceModal from "./EditNamespaceModal";
import { formatMaxDevices } from "./utils";

type AdminNamespacesParams = {
  page: number;
  search: string;
};

const DEFAULTS: AdminNamespacesParams = {
  page: 1,
  search: "",
};

function getOwnerEmail(namespace: Namespace): string {
  const owner = namespace.members?.find((m) => m.id === namespace.owner);
  return owner?.email || namespace.owner;
}

/**
 * Every namespace on the instance.
 */
export default function AdminNamespaces() {
  const navigate = useNavigate();
  const isAdmin = useAuthStore((s) => s.isAdmin);
  const {
    params,
    appliedSearch: searchTerm,
    setSearch,
    rows: namespaces,
    isLoading,
    isPlaceholderData,
    error,
    pagination,
  } = usePagedList({
    defaults: DEFAULTS,
    query: ({ page, search }: AdminNamespacesParams) =>
      adminNamespacesQueryOptions({ page, perPage: PER_PAGE, search }, isAdmin),
  });
  const [editTarget, setEditTarget] = useState<Namespace | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<Namespace | null>(null);

  const columns: Column<Namespace>[] = [
    {
      key: "name",
      header: "Name",
      render: (ns) => (
        <span
          className="text-sm font-medium text-text-primary group-hover:text-primary transition-colors block truncate max-w-[220px]"
          title={ns.name}
        >
          {ns.name}
        </span>
      ),
    },
    {
      key: "owner",
      header: "Owner",
      render: (ns) => (
        <span className="text-xs text-text-secondary">{getOwnerEmail(ns)}</span>
      ),
    },
    {
      key: "devices",
      header: "Devices",
      render: (ns) => (
        <span className="text-xs text-text-secondary">
          {ns.devices_accepted_count}
        </span>
      ),
    },
    {
      key: "max_devices",
      header: "Max Devices",
      render: (ns) => (
        <span className="text-xs text-text-secondary">
          {formatMaxDevices(ns.max_devices)}
        </span>
      ),
    },
    {
      key: "created",
      header: "Created",
      render: (ns) => (
        <span className="text-xs text-text-secondary whitespace-nowrap">
          {formatDateShort(ns.created_at)}
        </span>
      ),
    },
    {
      key: "actions",
      header: "Actions",
      headerClassName: "text-right",
      render: (ns) => (
        <div className="flex items-center justify-end gap-1">
          <IconButton
            variant="primary"
            title="Edit namespace"
            aria-label={`Edit ${ns.name}`}
            onClick={(e: MouseEvent) => {
              e.stopPropagation();
              setEditTarget(ns);
            }}
          >
            <PencilSquareIcon className="w-4 h-4" />
          </IconButton>
          <IconButton
            variant="danger"
            title="Delete namespace"
            aria-label={`Delete ${ns.name}`}
            onClick={(e: MouseEvent) => {
              e.stopPropagation();
              setDeleteTarget(ns);
            }}
          >
            <TrashIcon className="w-4 h-4" />
          </IconButton>
        </div>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        icon={<ServerStackIcon className="w-6 h-6" />}
        overline={adminNavSectionTitle("/admin/namespaces")}
        title="Namespaces"
        description="Manage all namespaces in the instance"
      />

      <SearchField
        className="mb-5"
        value={params.search}
        onChange={setSearch}
        placeholder="Search by name..."
        aria-label="Search namespaces by name"
      />

      <ApiErrorCallout error={error} />

      <DataTable
        columns={columns}
        data={namespaces}
        rowKey={(ns) => ns.tenant_id}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage="Loading namespaces..."
        {...pagination}
        itemLabel="namespace"
        onRowClick={(ns) => void navigate(`/admin/namespaces/${ns.tenant_id}`)}
        emptyState={
          <div className="text-center">
            <ServerStackIcon
              className="w-10 h-10 text-text-muted/30 mx-auto mb-3"
              strokeWidth={1}
            />
            <p className="text-xs font-mono text-text-muted">
              {searchTerm
                ? `No namespaces matching "${searchTerm}"`
                : "No namespaces found"}
            </p>
          </div>
        }
      />

      <EditNamespaceModal
        open={!!editTarget}
        onClose={() => setEditTarget(null)}
        namespace={editTarget}
      />

      <DeleteNamespaceDialog
        open={!!deleteTarget}
        onClose={() => setDeleteTarget(null)}
        namespace={deleteTarget}
      />
    </div>
  );
}
