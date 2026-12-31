import {
  ChevronUpIcon,
  ChevronDownIcon,
  ChevronUpDownIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Card } from "@shellhub/design-system/primitives";
import { Fragment, type ReactNode } from "react";
import PageLoader from "@/components/common/PageLoader";
import { useFriendly } from "@/stores/interfaceStore";
import Pagination from "./Pagination";

const TH_CLASS =
  "px-4 py-3 text-left text-2xs font-mono font-semibold uppercase tracking-compact text-text-muted whitespace-nowrap";

/**
 * Hides an element's content, keeping its box, so a skeleton drawn over it with `visible` shows
 * alone. It also switches off every transition inside the element.
 */
export const SKELETON_HIDDEN_CLASS =
  "relative invisible [&_*]:!transition-none";

function SkeletonBar() {
  return (
    <span
      aria-hidden="true"
      className="visible absolute inset-x-4 top-1/2 h-3 -translate-y-1/2 rounded bg-surface animate-pulse"
    />
  );
}

/**
 * One column: how to head it, and how to render a cell from a row. key is also what a sortable
 * header reports, so it has to match the field the API sorts on.
 */
export interface Column<T> {
  key: string;
  header: string;
  headerClassName?: string;
  sortable?: boolean;
  render: (row: T) => ReactNode;
}

/**
 * Props of DataTable. rowKey has to be stable across renders — React keys off it, and an index
 * would remount every row when the list is sorted or paged. onRowClick puts each row in the tab
 * order and also fires on Enter or Space pressed on the row itself; a link or button inside a row
 * keeps its own keys, but has to stop its click from reaching the row.
 *
 * isPlaceholderData marks data as the previous page's, kept while the next one loads. Its rows,
 * expanded row included, keep their height but hide their content behind a skeleton bar per cell,
 * so the controls inside them can be neither clicked nor focused; the rows themselves leave the tab
 * order and ignore clicks, Enter and Space, whatever onRowClick says. Empty placeholder data shows
 * the loader, as isLoading does. The table is aria-busy while either is set.
 */
export interface DataTableProps<T> {
  columns: Column<T>[];
  data: T[];
  rowKey: (row: T, index: number) => string;

  label?: string;

  page?: number;
  totalPages?: number;
  totalCount?: number;
  itemLabel?: string;
  onPageChange?: (page: number) => void;

  sortField?: string;
  sortOrder?: "asc" | "desc";
  onSort?: (field: string) => void;

  onRowClick?: (row: T) => void;
  rowClassName?: (row: T) => string | undefined;

  sectionOf?: (row: T) => string | undefined;

  expandedRowKey?: string | null;
  renderExpandedRow?: (row: T) => ReactNode;

  isLoading?: boolean;
  isPlaceholderData?: boolean;
  loadingMessage?: string;
  emptyState?: ReactNode;
  emptyMessage?: string;

  noWrapper?: boolean;
}

function SortIndicator({
  field,
  sortField,
  sortOrder,
}: {
  field: string;
  sortField?: string;
  sortOrder?: "asc" | "desc";
}) {
  if (field !== sortField) {
    return (
      <ChevronUpDownIcon
        className="w-3 h-3 inline ml-0.5 text-text-muted/40"
        strokeWidth={2.5}
      />
    );
  }
  if (sortOrder === "asc") {
    return (
      <ChevronUpIcon className="w-3 h-3 inline ml-0.5" strokeWidth={2.5} />
    );
  }
  if (sortOrder === "desc") {
    return (
      <ChevronDownIcon className="w-3 h-3 inline ml-0.5" strokeWidth={2.5} />
    );
  }
  return null;
}

function getAriaSort(
  colKey: string,
  sortField: string | undefined,
  sortOrder: "asc" | "desc" | undefined,
): "ascending" | "descending" | "none" {
  if (colKey !== sortField) return "none";
  if (sortOrder === "asc") return "ascending";
  if (sortOrder === "desc") return "descending";
  return "none";
}

function Frame({ bare, children }: { bare: boolean; children: ReactNode }) {
  return bare ? children : <Card className="overflow-hidden">{children}</Card>;
}

/**
 * The console's table: header, rows, loading and empty states, and sortable columns. Every list
 * page uses it, which is what keeps them consistent without each reimplementing a <table>. The
 * friendly interface draws it on the page, without the card around it.
 */
export default function DataTable<T>({
  columns,
  data,
  rowKey,
  label,
  page,
  totalPages,
  totalCount,
  itemLabel,
  onPageChange,
  sortField,
  sortOrder,
  onSort,
  onRowClick,
  rowClassName,
  sectionOf,
  expandedRowKey,
  renderExpandedRow,
  isLoading,
  isPlaceholderData = false,
  loadingMessage = "Loading...",
  emptyState,
  emptyMessage = "No data available",
  noWrapper = false,
}: DataTableProps<T>) {
  const friendly = useFriendly();
  const hasPagination =
    page !== undefined &&
    totalPages !== undefined &&
    onPageChange !== undefined;

  const tableContent = (
    <div className="overflow-x-auto">
      <table
        className={cn("w-full", friendly && "friendly-table")}
        aria-label={label}
        aria-busy={isLoading || isPlaceholderData || undefined}
      >
        <thead>
          <tr
            className={cn(
              "border-b border-border",
              !friendly && "bg-surface/50",
            )}
          >
            {columns.map((col) => {
              const isSortable = !!(col.sortable && onSort);
              return (
                <th
                  key={col.key}
                  className={cn(TH_CLASS, col.headerClassName)}
                  aria-sort={
                    isSortable
                      ? getAriaSort(col.key, sortField, sortOrder)
                      : undefined
                  }
                >
                  {isSortable ? (
                    <button
                      type="button"
                      onClick={() => onSort(col.key)}
                      aria-label={`Sort by ${col.header}`}
                      className="text-2xs font-mono font-semibold uppercase tracking-compact text-text-muted inline-flex items-center rounded-sm hover:text-text-primary transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary/50"
                    >
                      {col.header}
                      <SortIndicator
                        field={col.key}
                        sortField={sortField}
                        sortOrder={sortOrder}
                      />
                    </button>
                  ) : (
                    col.header
                  )}
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody className="divide-y divide-border/60">
          {(isLoading || isPlaceholderData) && data.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-16 text-center">
                <PageLoader label={loadingMessage} showLabel padding="none" />
              </td>
            </tr>
          ) : data.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-16 text-center">
                {emptyState ?? (
                  <p className="text-xs text-text-muted">{emptyMessage}</p>
                )}
              </td>
            </tr>
          ) : (
            <>
              {data.map((row, index) => {
                const extraClass = rowClassName?.(row) ?? "";
                const clickHandler = isPlaceholderData ? undefined : onRowClick;
                const isClickable = !!clickHandler;
                const key = rowKey(row, index);
                const isExpanded =
                  !!renderExpandedRow && expandedRowKey === key;
                const section = sectionOf?.(row);
                const showSection =
                  section !== undefined &&
                  section !==
                    (index > 0 ? sectionOf?.(data[index - 1]) : undefined);
                return (
                  <Fragment key={key}>
                    {showSection && (
                      <tr>
                        <td
                          colSpan={columns.length}
                          className="px-4 pt-2 pb-2 font-mono text-2xs uppercase tracking-label text-text-muted/70"
                        >
                          {section}
                        </td>
                      </tr>
                    )}
                    <tr
                      onClick={
                        clickHandler ? () => clickHandler(row) : undefined
                      }
                      onKeyDown={
                        clickHandler
                          ? (e) => {
                              if (
                                e.target === e.currentTarget &&
                                (e.key === "Enter" || e.key === " ")
                              ) {
                                e.preventDefault();
                                clickHandler(row);
                              }
                            }
                          : undefined
                      }
                      tabIndex={isClickable ? 0 : undefined}
                      className={cn(
                        "group transition-colors",
                        isClickable && friendly && "friendly-row",
                        isClickable &&
                          cn(
                            "cursor-pointer focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary/50 focus-visible:-outline-offset-2",
                            !friendly && "hover:bg-hover-subtle",
                          ),
                        extraClass,
                      )}
                    >
                      {columns.map((col) => (
                        <td
                          key={col.key}
                          className={cn(
                            "px-4 py-3.5",
                            isPlaceholderData && SKELETON_HIDDEN_CLASS,
                          )}
                        >
                          {isPlaceholderData && <SkeletonBar />}
                          {col.render(row)}
                        </td>
                      ))}
                    </tr>
                    {isExpanded && (
                      <tr>
                        <td
                          colSpan={columns.length}
                          className={cn(
                            "p-0",
                            isPlaceholderData && SKELETON_HIDDEN_CLASS,
                          )}
                        >
                          {isPlaceholderData && <SkeletonBar />}
                          {renderExpandedRow(row)}
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </>
          )}
        </tbody>
      </table>
    </div>
  );

  return (
    <>
      {noWrapper ? tableContent : <Frame bare={friendly}>{tableContent}</Frame>}

      {hasPagination && (
        <Pagination
          page={page}
          totalPages={totalPages}
          totalCount={totalCount}
          itemLabel={itemLabel}
          onPageChange={onPageChange}
        />
      )}
    </>
  );
}
