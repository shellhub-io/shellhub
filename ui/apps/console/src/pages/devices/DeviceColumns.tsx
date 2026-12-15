import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ChevronDownIcon, ViewColumnsIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Checkbox, Dropdown } from "@shellhub/design-system/primitives";
import { getTags, getTagsQueryKey } from "@/client";
import { paginatedQueryOptions } from "@/api/pagination";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { MAX_TAG_COLUMNS } from "@/stores/deviceColumnsStore";
import { propertyFilter, toBase64Json } from "@/utils/encoding";
import { CountBadge, TOOLBAR_CONTROL } from "./toolbar";

const SEARCH_PAGE = 100;

/**
 * The Devices page's Columns button: a menu listing the shown tag columns first, then the
 * namespace's tags whose name contains the search, read from the API so a namespace past one page
 * of tags is searchable too. Each tag is a checkbox that adds or removes it as a column, and a tag
 * not yet shown is disabled once MAX_TAG_COLUMNS are.
 */
export default function DeviceColumns({
  shown,
  onShow,
  onHide,
}: {
  shown: string[];
  onShow: (tag: string) => void;
  onHide: (tag: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const query = useDebouncedValue(search.trim());
  const { data } = useQuery({
    ...paginatedQueryOptions(getTags, getTagsQueryKey, {
      query: {
        page: 1,
        per_page: SEARCH_PAGE,
        ...(query
          ? {
              filter: toBase64Json([propertyFilter("name", "contains", query)]),
            }
          : {}),
      },
    }),
    enabled: open,
  });
  const full = shown.length >= MAX_TAG_COLUMNS;
  const matching = [
    ...shown.filter((tag) => tag.toLowerCase().includes(query.toLowerCase())),
    ...(data?.data ?? [])
      .map((tag) => tag.name)
      .filter((name) => !shown.includes(name)),
  ];

  return (
    <Dropdown
      mode="content"
      portal
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) setSearch("");
      }}
    >
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            TOOLBAR_CONTROL,
            shown.length > 0 && "bg-primary/10 text-primary border-primary/25",
          )}
        >
          <ViewColumnsIcon className="w-3.5 h-3.5" strokeWidth={2} />
          Columns{" "}
          {shown.length > 0 && (
            <CountBadge count={shown.length} tone="active" />
          )}
          <ChevronDownIcon
            className={cn("w-3 h-3 transition-transform", open && "rotate-180")}
            strokeWidth={2}
          />
        </button>
      </Dropdown.Trigger>

      <Dropdown.Panel aria-label="Device list columns" className="w-[260px]">
        <p className="px-3 pt-2.5 pb-1 text-2xs font-mono font-semibold uppercase tracking-label text-text-muted">
          Show tags as columns
        </p>
        <div className="px-3 pb-2">
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search tags..."
            aria-label="Search tags"
            className="w-full px-2.5 py-1.5 bg-card border border-border rounded-lg text-xs text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary/50 transition-all"
          />
        </div>
        <ul className="max-h-[220px] overflow-y-auto pb-1.5">
          {matching.map((tag) => {
            const checked = shown.includes(tag);
            return (
              <li key={tag}>
                <label
                  className={cn(
                    "flex items-center gap-2 px-3 py-1.5 text-xs text-text-primary hover:bg-hover-medium cursor-pointer",
                    !checked && full && "text-text-muted cursor-not-allowed",
                  )}
                >
                  <Checkbox
                    checked={checked}
                    disabled={!checked && full}
                    onChange={() => (checked ? onHide(tag) : onShow(tag))}
                  />
                  <span className="truncate">{tag}</span>
                </label>
              </li>
            );
          })}
          {matching.length === 0 && (
            <li className="px-3 py-1.5 text-2xs text-text-muted">
              No tags found
            </li>
          )}
        </ul>
        {full && (
          <p className="px-3 py-2 border-t border-border text-2xs text-text-muted">
            Up to {MAX_TAG_COLUMNS} tag columns.
          </p>
        )}
      </Dropdown.Panel>
    </Dropdown>
  );
}
