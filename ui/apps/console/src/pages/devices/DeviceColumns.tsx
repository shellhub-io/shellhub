import { useState } from "react";
import { Link, useLocation, useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  ChevronDownIcon,
  LinkIcon,
  ViewColumnsIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Checkbox, Dropdown } from "@shellhub/design-system/primitives";
import { getTags, getTagsQueryKey } from "@/client";
import { paginatedQueryOptions } from "@/api/pagination";
import { useCopy } from "@/hooks/useCopy";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useScrollEdges } from "@/hooks/useScrollEdges";
import ScrollFades from "@/components/common/ScrollFades";
import {
  columnKeys,
  COLUMNS_PARAM,
  countedTagColumns,
  MAX_TAG_COLUMNS,
  OPTIONAL_BUILTIN_COLUMNS,
  useDeviceColumns,
  type BuiltinColumn,
  type ColumnSource,
  type ColumnView,
} from "@/stores/deviceColumnsStore";
import {
  DEVICE_LABEL_PREFIX,
  isSystemTag,
  SYSTEM_TAGS,
  tagDisplayName,
} from "@/utils/systemTags";
import {
  groupFilter,
  operatorFilter,
  orJoined,
  propertyFilter,
  toBase64Json,
} from "@/utils/encoding";
import { CountBadge, TOOLBAR_CONTROL } from "./toolbar";

const SEARCH_PAGE = 100;

const GROUP_LABEL =
  "px-3 pt-2.5 pb-1 text-2xs font-mono font-semibold uppercase tracking-label text-text-muted";

const ROW =
  "flex items-center gap-2 px-3 py-1.5 text-xs text-text-primary hover:bg-hover-medium cursor-pointer";

function ColumnToggle({
  label,
  title,
  checked,
  disabled = false,
  onChange,
}: {
  label: string;
  title?: string;
  checked: boolean;
  disabled?: boolean;
  onChange: () => void;
}) {
  return (
    <li>
      <label
        title={title}
        className={cn(ROW, disabled && "text-text-muted cursor-not-allowed")}
      >
        <Checkbox checked={checked} disabled={disabled} onChange={onChange} />
        <span className="truncate">{label}</span>
      </label>
    </li>
  );
}

const FOOTER_ACTION =
  "inline-flex items-center gap-1 text-2xs font-medium text-primary hover:underline";

const SOURCE_NOTE: Record<ColumnSource, string> = {
  url: "Columns from a shared link.",
  user: "Your columns.",
  namespace: "The namespace's default columns.",
  builtin: "The default columns.",
};

function ColumnViewFooter({ view }: { view: ColumnView }) {
  const { source, reset } = useDeviceColumns();
  const { namespace } = useCurrentNamespace();
  const canSetDefault = useHasPermission("NamespaceUpdate");
  const copy = useCopy();
  const [searchParams] = useSearchParams();
  const { pathname } = useLocation();
  const [copied, setCopied] = useState(false);
  const hasDefault =
    (namespace?.settings?.device_list_columns ?? []).length > 0;

  const copyLink = () => {
    const params = new URLSearchParams(searchParams);
    params.set(COLUMNS_PARAM, columnKeys(view).join(","));
    copy(`${window.location.origin}${pathname}?${params.toString()}`);
    setCopied(true);
  };

  return (
    <div className="px-3 py-2 border-t border-border space-y-1">
      <p className="text-2xs text-text-muted">
        {SOURCE_NOTE[source]}{" "}
        {source === "url" && (
          <button type="button" className={FOOTER_ACTION} onClick={reset}>
            Use mine
          </button>
        )}
        {source === "user" && (
          <button type="button" className={FOOTER_ACTION} onClick={reset}>
            {hasDefault ? "Use the namespace default" : "Reset"}
          </button>
        )}
      </p>
      <div className="flex items-center justify-between gap-3">
        <button type="button" className={FOOTER_ACTION} onClick={copyLink}>
          <LinkIcon className="w-3 h-3" strokeWidth={2} />
          {copied ? "Link copied" : "Copy link to this view"}
        </button>
        {canSetDefault && (
          <Link to="/settings/general" className={FOOTER_ACTION}>
            Namespace default
          </Link>
        )}
      </div>
    </div>
  );
}

/**
 * The Devices page's Columns button: a search over the whole menu, then three groups of the columns
 * whose name contains it. Built-in lists the built-in columns a user may hide. Device facts lists
 * the system tags, by their readable names, in the order the server lists them. Tags lists the
 * shown user tag columns, then the namespace's user tags and the labels its devices report, read
 * from the API so a namespace past one page of tags is searchable too. A group with no match is
 * left out, except Tags, which says so. The groups scroll under the search, so the menu keeps the
 * Filters menu's size. Each entry is a checkbox that shows or hides its column. A user tag not yet
 * shown is disabled once MAX_TAG_COLUMNS user tags are; device facts do not count against it. The
 * groups fade at an edge with more past it. The footer says where the shown columns come from, goes
 * back from a shared view or the user's own columns, copies a link carrying them, and links a
 * member with NamespaceUpdate to the namespace default in the general settings.
 */
export default function DeviceColumns({
  shown,
  onShow,
  onHide,
  hiddenBuiltins,
  onToggleBuiltin,
}: {
  shown: string[];
  onShow: (tag: string) => void;
  onHide: (tag: string) => void;
  hiddenBuiltins: BuiltinColumn[];
  onToggleBuiltin: (column: BuiltinColumn) => void;
}) {
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const query = useDebouncedValue(search.trim());
  const {
    ref: scrollRef,
    moreAbove,
    moreBelow,
  } = useScrollEdges<HTMLDivElement>();
  const { data } = useQuery({
    ...paginatedQueryOptions(getTags, getTagsQueryKey, {
      query: {
        page: 1,
        per_page: SEARCH_PAGE,
        filter: toBase64Json([
          operatorFilter("and"),
          groupFilter(
            ...orJoined([
              propertyFilter("system", "bool", false),
              propertyFilter("name", "contains", DEVICE_LABEL_PREFIX),
            ]),
          ),
          ...(query ? [propertyFilter("name", "contains", query)] : []),
        ]),
      },
    }),
    enabled: open,
  });
  const matches = (label: string) =>
    label.toLowerCase().includes(query.toLowerCase());
  const builtins = OPTIONAL_BUILTIN_COLUMNS.filter(({ label }) =>
    matches(label),
  );
  const facts = SYSTEM_TAGS.filter((tag) => matches(tagDisplayName(tag)));
  const shownUserTags = shown.filter((tag) => !isSystemTag(tag));
  const full = countedTagColumns(shown) >= MAX_TAG_COLUMNS;
  const matching = [
    ...shownUserTags.filter(matches),
    ...(data?.data ?? [])
      .map((tag) => tag.name)
      .filter((name) => !shown.includes(name)),
  ];
  const toggle = (tag: string) =>
    shown.includes(tag) ? onHide(tag) : onShow(tag);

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

      <Dropdown.Panel aria-label="Device list columns" className="w-[320px]">
        <div className="p-2 border-b border-border">
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Search columns..."
            aria-label="Search columns"
            className="w-full px-2.5 py-1.5 bg-card border border-border rounded-lg text-xs text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary/50 focus:ring-1 focus:ring-primary/20 transition-all"
          />
        </div>

        <div className="relative">
          <div ref={scrollRef} className="max-h-[360px] overflow-y-auto">
            {builtins.length > 0 && (
              <>
                <p className={GROUP_LABEL}>Built-in</p>
                <ul aria-label="Built-in columns" className="pb-1.5">
                  {builtins.map(({ key, label }) => (
                    <ColumnToggle
                      key={key}
                      label={label}
                      checked={!hiddenBuiltins.includes(key)}
                      onChange={() => onToggleBuiltin(key)}
                    />
                  ))}
                </ul>
              </>
            )}

            {facts.length > 0 && (
              <>
                <p
                  className={cn(
                    GROUP_LABEL,
                    builtins.length > 0 && "border-t border-border",
                  )}
                >
                  Device facts
                </p>
                <ul aria-label="Device fact columns" className="pb-1.5">
                  {facts.map((tag) => (
                    <ColumnToggle
                      key={tag}
                      label={tagDisplayName(tag)}
                      title={tag}
                      checked={shown.includes(tag)}
                      onChange={() => toggle(tag)}
                    />
                  ))}
                </ul>
              </>
            )}

            <p
              className={cn(
                GROUP_LABEL,
                builtins.length + facts.length > 0 && "border-t border-border",
              )}
            >
              Tags
            </p>
            <ul aria-label="Tag columns" className="pb-1.5">
              {matching.map((tag) => {
                const checked = shown.includes(tag);
                return (
                  <ColumnToggle
                    key={tag}
                    label={tag}
                    checked={checked}
                    disabled={!checked && full}
                    onChange={() => toggle(tag)}
                  />
                );
              })}
              {matching.length === 0 && (
                <li className="px-3 py-1.5 text-2xs text-text-muted">
                  No tags found
                </li>
              )}
            </ul>
          </div>
          <ScrollFades moreAbove={moreAbove} moreBelow={moreBelow} />
        </div>
        {full && (
          <p className="px-3 py-2 border-t border-border text-2xs text-text-muted">
            Up to {MAX_TAG_COLUMNS} tag columns.
          </p>
        )}
        <ColumnViewFooter view={{ tags: shown, hidden: hiddenBuiltins }} />
      </Dropdown.Panel>
    </Dropdown>
  );
}
