import {
  TagIcon,
  ChevronDownIcon,
  CheckIcon,
  Cog6ToothIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { useTags } from "@/hooks/useTagRequests";

const MENU_KEYS = ["ArrowDown", "ArrowUp", "Escape"];

/**
 * TagFilterList is the tag filter's body: a search over the namespace's tags, each one toggled on or
 * off, then Clear all while any is active and Manage tags. Its rows are Dropdown.Items, so it must
 * sit in the Dropdown.Panel of a Dropdown in menu mode, with autoFocusItems false so that the search
 * field keeps the focus. Toggling a tag keeps that dropdown open;
 * Clear all and Manage tags close it. Of the keys pressed in the search field, only the vertical
 * arrows and Escape reach the dropdown.
 */
export function TagFilterList({
  filterTags,
  onAdd,
  onRemove,
  onClearAll,
  onManageTags,
}: {
  filterTags: string[];
  onAdd: (tag: string) => void;
  onRemove: (tag: string) => void;
  onClearAll: () => void;
  onManageTags: () => void;
}) {
  const { tags: tagObjects } = useTags();
  const allTags = tagObjects.map((t) => t.name);
  const [search, setSearch] = useState("");

  const filtered = allTags.filter((t) =>
    t.toLowerCase().includes(search.toLowerCase()),
  );
  const hasActive = filterTags.length > 0;

  return (
    <>
      <div className="p-2 border-b border-border">
        <input
          type="text"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          onKeyDown={(e) => {
            if (!MENU_KEYS.includes(e.key)) e.stopPropagation();
          }}
          placeholder="Search tags..."
          aria-label="Search tags"
          className="w-full px-2.5 py-1.5 bg-card border border-border rounded-lg text-xs text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary/50 focus:ring-1 focus:ring-primary/20 transition-all"
        />
      </div>

      <div className="max-h-[200px] overflow-y-auto p-1">
        {filtered.length === 0 ? (
          <p className="px-2.5 py-3 text-2xs text-text-muted text-center">
            No tags found
          </p>
        ) : (
          filtered.map((tag) => {
            const active = filterTags.includes(tag);
            return (
              <Dropdown.Item
                key={tag}
                role="menuitemcheckbox"
                aria-checked={active}
                label={tag}
                closeOnSelect={false}
                onSelect={() => {
                  if (active) onRemove(tag);
                  else onAdd(tag);
                }}
                className="gap-2"
              >
                <span
                  className={cn(
                    "w-3.5 h-3.5 rounded border flex items-center justify-center shrink-0 transition-all",
                    active
                      ? "bg-primary border-primary"
                      : "border-text-muted/30",
                  )}
                >
                  {active && (
                    <CheckIcon
                      className="w-2.5 h-2.5 text-white"
                      strokeWidth={3}
                    />
                  )}
                </span>
                <span
                  className={cn(
                    "truncate",
                    active ? "text-primary font-medium" : "text-text-secondary",
                  )}
                >
                  {tag}
                </span>
              </Dropdown.Item>
            );
          })
        )}
      </div>

      <div className="p-2 border-t border-border space-y-1">
        {hasActive && (
          <Dropdown.Item
            label="Clear all"
            onSelect={onClearAll}
            className="text-2xs text-text-muted hover:text-text-primary"
          >
            Clear all
          </Dropdown.Item>
        )}
        <Dropdown.Item
          label="Manage tags"
          onSelect={onManageTags}
          className="text-2xs text-primary hover:text-primary/80 font-medium gap-1"
        >
          <Cog6ToothIcon className="w-3 h-3" strokeWidth={2} />
          Manage tags
        </Dropdown.Item>
      </div>
    </>
  );
}

/**
 * The tag filter above a list. Selecting several narrows to devices carrying all of them, which
 * is why removal is offered inline rather than by reopening the menu.
 */
function TagFilterDropdown({
  filterTags,
  onAdd,
  onRemove,
  onClearAll,
  onManageTags,
}: {
  filterTags: string[];
  onAdd: (tag: string) => void;
  onRemove: (tag: string) => void;
  onClearAll: () => void;
  onManageTags: () => void;
}) {
  const [open, setOpen] = useState(false);
  const hasActive = filterTags.length > 0;

  return (
    <Dropdown portal autoFocusItems={false} open={open} onOpenChange={setOpen}>
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            "flex items-center gap-1.5 h-9 px-3 text-xs font-medium rounded-md border transition-all duration-150",
            hasActive
              ? "bg-primary/15 text-primary border-primary/25"
              : "bg-card text-text-muted border-border hover:text-text-secondary hover:border-border",
          )}
        >
          <TagIcon className="w-3 h-3" strokeWidth={2} />
          Tags
          {hasActive && (
            <span className="w-4 h-4 rounded-full bg-primary text-white text-3xs font-bold flex items-center justify-center leading-none">
              {filterTags.length}
            </span>
          )}
          <ChevronDownIcon
            className={cn("w-3 h-3 transition-transform", open && "rotate-180")}
            strokeWidth={2}
          />
        </button>
      </Dropdown.Trigger>

      <Dropdown.Panel aria-label="Filter by tags" className="w-[240px]">
        <TagFilterList
          filterTags={filterTags}
          onAdd={onAdd}
          onRemove={onRemove}
          onClearAll={onClearAll}
          onManageTags={onManageTags}
        />
      </Dropdown.Panel>
    </Dropdown>
  );
}

export default TagFilterDropdown;
