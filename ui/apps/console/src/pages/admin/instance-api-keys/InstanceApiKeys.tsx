import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { KeyIcon, TrashIcon, NoSymbolIcon } from "@heroicons/react/24/outline";
import { Button, IconButton } from "@shellhub/design-system/primitives";
import { cn } from "@shellhub/design-system/cn";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useRowAction } from "@/hooks/useRowAction";
import { paginatedQueryOptions } from "@/api/pagination";
import { usePagedList } from "@/hooks/usePagedList";
import {
  deleteInstanceApiKeyMutation,
  listInstanceApiKeys,
  listInstanceApiKeysQueryKey,
  type InstanceApiKey,
} from "@/client";
import PageHeader from "@/components/common/PageHeader";
import { adminNavSectionTitle } from "@/components/layout/adminNav";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import { type Column } from "@/components/common/DataTable";
import ApiKeyList from "@/components/common/ApiKeyList";
import { formatDateShort } from "@/utils/date";
import { PER_PAGE } from "@/utils/pagination";
import GenerateInstanceKeyModal from "./GenerateInstanceKeyModal";
import ObjectName from "@/components/common/ObjectName";

type InstanceApiKeyListParams = {
  page: number;
};

const INSTANCE_API_KEY_LIST_DEFAULTS: InstanceApiKeyListParams = { page: 1 };

function hasExpired(expiresAt: string) {
  return new Date(expiresAt).getTime() <= Date.now();
}

/**
 * The instance API keys page of the admin panel. These keys authenticate as an instance
 * administrator rather than as a member of a namespace, so they are managed here rather than
 * alongside a namespace's own keys.
 */
function InstanceApiKeys() {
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
    defaults: INSTANCE_API_KEY_LIST_DEFAULTS,
    query: ({ page }: InstanceApiKeyListParams) =>
      paginatedQueryOptions(listInstanceApiKeys, listInstanceApiKeysQueryKey, {
        query: { page, per_page: PER_PAGE, order_by: "desc" },
      }),
  });
  const page = params.page;

  const invalidateKeys = useInvalidateByIds("listInstanceApiKeys");
  const revokeKeyMutation = useMutation({
    ...deleteInstanceApiKeyMutation(),
    onSuccess: invalidateKeys,
  });
  const revokeKey = useRowAction({
    item: "instance API key",
    verb: "revoke",
    run: (key: InstanceApiKey) =>
      revokeKeyMutation.mutateAsync({ path: { name: key.name } }),
  });
  const [generateOpen, setGenerateOpen] = useState(false);

  const columns: Column<InstanceApiKey>[] = [
    {
      key: "name",
      header: "Name",
      render: (key) => (
        <span
          className="text-sm font-medium text-text-primary block truncate max-w-[220px]"
          title={key.name}
        >
          {key.name}
        </span>
      ),
    },
    {
      key: "created_at",
      header: "Created",
      render: (key) => (
        <span className="text-xs text-text-secondary whitespace-nowrap">
          {formatDateShort(key.created_at)}
        </span>
      ),
    },
    {
      key: "expires_at",
      header: "Expires",
      render: (key) => (
        <span
          className={cn(
            "text-xs whitespace-nowrap",
            hasExpired(key.expires_at)
              ? "text-accent-red"
              : "text-text-secondary",
          )}
        >
          {formatDateShort(key.expires_at)}
        </span>
      ),
    },
    {
      key: "actions",
      header: "Actions",
      headerClassName: "text-right",
      render: (key) => (
        <div className="flex items-center justify-end gap-1">
          <IconButton
            variant="danger"
            title="Revoke"
            aria-label="Revoke instance API key"
            onClick={() => revokeKey.open(key)}
          >
            <TrashIcon className="w-4 h-4" />
          </IconButton>
        </div>
      ),
    },
  ];

  return (
    <div className="animate-fade-in">
      <PageHeader
        icon={<KeyIcon className="w-6 h-6" />}
        overline={adminNavSectionTitle("/admin/instance-api-keys")}
        title="Instance API Keys"
        description="Credentials that authenticate automation as an instance administrator"
      >
        <Button
          onClick={() => setGenerateOpen(true)}
          icon={<KeyIcon className="w-4 h-4" strokeWidth={2} />}
        >
          Generate Key
        </Button>
      </PageHeader>

      <ApiKeyList
        columns={columns}
        keys={apiKeys}
        totalCount={totalCount}
        isExpired={(key) => hasExpired(key.expires_at)}
        error={error}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage="Loading instance API keys..."
        emptyTitle="No instance API keys yet"
        emptyHint="Generate a key to automate the admin API"
        page={page}
        totalPages={totalPages}
        onPageChange={setPage}
      />

      <GenerateInstanceKeyModal
        open={generateOpen}
        onClose={() => setGenerateOpen(false)}
      />
      <ConfirmDialog
        open={!!revokeKey.target}
        onClose={revokeKey.close}
        onConfirm={revokeKey.confirm}
        icon={<NoSymbolIcon />}
        title="Revoke instance API key"
        description={
          <>
            Automation using <ObjectName>{revokeKey.target?.name}</ObjectName>{" "}
            stops working right away.
          </>
        }
        confirmLabel="Revoke key"
        errorMessage={revokeKey.error}
      />
    </div>
  );
}

export default InstanceApiKeys;
