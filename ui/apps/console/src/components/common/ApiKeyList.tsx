import { KeyIcon } from "@heroicons/react/24/outline";
import type { ReactNode } from "react";
import DataTable, { type Column } from "@/components/common/DataTable";
import ApiErrorCallout from "./ApiErrorCallout";

interface ApiKeyListProps<T extends { name: string }> {
  columns: Column<T>[];
  keys: T[];
  totalCount: number;
  isExpired: (key: T) => boolean;
  error: Error | null;
  isLoading: boolean;
  isPlaceholderData: boolean;
  loadingMessage: string;
  emptyTitle: string;
  emptyHint: string;
  page: number;
  totalPages: number;
  onPageChange: (page: number) => void;
  sortField?: string;
  sortOrder?: "asc" | "desc";
  onSort?: (field: string) => void;
  action?: ReactNode;
}

/**
 * ApiKeyList renders a paginated table of API keys, keyed by name, under a count of the keys and
 * the list error, if any. Expired keys get a red row accent. `action` sits on the right of the
 * count.
 */
export default function ApiKeyList<T extends { name: string }>({
  columns,
  keys,
  totalCount,
  isExpired,
  error,
  isLoading,
  isPlaceholderData,
  loadingMessage,
  emptyTitle,
  emptyHint,
  page,
  totalPages,
  onPageChange,
  sortField,
  sortOrder,
  onSort,
  action,
}: ApiKeyListProps<T>) {
  return (
    <>
      <div className="flex items-center justify-between mb-5">
        <p className="text-sm text-text-muted">
          {totalCount} key{totalCount !== 1 ? "s" : ""}
        </p>
        {action}
      </div>

      <ApiErrorCallout error={error} />

      <DataTable
        columns={columns}
        data={keys}
        rowKey={(key) => key.name}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage={loadingMessage}
        page={page}
        totalPages={totalPages}
        onPageChange={onPageChange}
        sortField={sortField}
        sortOrder={sortOrder}
        onSort={onSort}
        rowClassName={(key) =>
          isExpired(key)
            ? "bg-accent-red/[0.03] border-l-2 border-l-accent-red/50"
            : "border-l-2 border-l-transparent"
        }
        emptyState={
          <div className="text-center">
            <KeyIcon className="w-10 h-10 text-text-muted/30 mx-auto mb-3" />
            <p className="text-sm text-text-muted">{emptyTitle}</p>
            <p className="text-2xs text-text-muted/60 mt-1">{emptyHint}</p>
          </div>
        }
      />
    </>
  );
}
