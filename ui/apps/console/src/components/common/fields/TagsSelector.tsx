import { useState } from "react";
import { XMarkIcon } from "@heroicons/react/24/outline";
import { Dropdown, IconButton } from "@shellhub/design-system/primitives";
import { cn } from "@shellhub/design-system/cn";
import { useTags } from "@/hooks/useTagRequests";
import FieldLabel from "@/components/common/fields/FieldLabel";
import FieldError from "@/components/common/fields/FieldError";
import FieldHint from "@/components/common/fields/FieldHint";
import TagValueInputs from "@/components/common/fields/TagValueInputs";
import { MAX_SELECTOR_TAGS, parseTagSelector } from "@/utils/tagSelector";

/**
 * Picks up to max tags from the namespace's existing ones. With withValues, each picked tag also
 * takes an optional value through TagValueInputs, worded for a value set on a device when
 * withValues is "set", and selected holds entries as the API takes them:
 * the name alone, or `name=value`. withDeviceLabels also offers the labels devices report, as
 * useTags describes; never set it where the picked tags select devices.
 */
export default function TagsSelector({
  id,
  label,
  selected,
  onChange,
  error,
  hint,
  max = MAX_SELECTOR_TAGS,
  withValues = false,
  withDeviceLabels = false,
}: {
  id: string;
  label: string;
  selected: string[];
  onChange: (tags: string[]) => void;
  error?: string;
  hint?: string;
  max?: number;
  withValues?: boolean | "set";
  withDeviceLabels?: boolean;
}) {
  const { tags: allTags, isLoading: loading } = useTags({ withDeviceLabels });
  const tags = allTags.map((t) => t.name);
  const [search, setSearch] = useState("");

  const picked = selected.map(parseTagSelector);
  const pickedNames = picked.map((p) => p.name);

  const filtered = tags.filter(
    (t) =>
      t.toLowerCase().includes(search.toLowerCase()) &&
      !pickedNames.includes(t),
  );

  const toggle = (tag: string) => {
    if (pickedNames.includes(tag))
      onChange(selected.filter((_, i) => pickedNames[i] !== tag));
    else if (selected.length < max) onChange([...selected, tag]);
  };

  const errorId = `${id}-error`;
  const hintId = `${id}-hint`;
  const describedBy = error ? errorId : hint ? hintId : undefined;

  return (
    <div>
      <FieldLabel htmlFor={id} hideLabel>
        {label}
      </FieldLabel>
      <Dropdown mode="combobox" placement="bottom">
        <Dropdown.Anchor
          role="presentation"
          className={cn(
            "flex flex-wrap gap-1.5 min-h-[42px] px-3 py-2 bg-card border rounded-lg cursor-text transition-all",
            "border-border",
            error && "border-accent-red/50",
          )}
        >
          {pickedNames.map((tag) => (
            <span
              key={tag}
              className="inline-flex items-center gap-1 px-2 py-0.5 bg-primary/10 text-primary text-xs rounded-md font-medium"
            >
              {tag}
              <IconButton
                size="sm"
                aria-label="Remove tag"
                onClick={(e) => {
                  e.stopPropagation();
                  toggle(tag);
                }}
              >
                <XMarkIcon className="w-3 h-3" strokeWidth={2} />
              </IconButton>
            </span>
          ))}
          <Dropdown.Input
            id={id}
            value={search}
            onChange={(val) => setSearch(val)}
            placeholder={selected.length === 0 ? "Search tags..." : ""}
            aria-invalid={error ? true : undefined}
            aria-describedby={describedBy}
            className="flex-1 min-w-[80px] bg-transparent text-sm text-text-primary placeholder:text-text-secondary outline-none"
          />
        </Dropdown.Anchor>
        <Dropdown.Panel className="max-h-48">
          {loading ? (
            <div className="px-3 py-2 text-xs text-text-muted">
              Loading tags...
            </div>
          ) : filtered.length === 0 ? (
            <div className="px-3 py-2 text-xs text-text-muted">
              No tags found
            </div>
          ) : (
            filtered.map((tag) => (
              <Dropdown.Item
                key={tag}
                label={tag}
                closeOnSelect={false}
                onSelect={() => {
                  toggle(tag);
                  setSearch("");
                }}
                className="px-3 py-2 text-sm"
              >
                {tag}
              </Dropdown.Item>
            ))
          )}
        </Dropdown.Panel>
      </Dropdown>
      {withValues && (
        <TagValueInputs
          id={id}
          entries={selected}
          onChange={onChange}
          mode={withValues === "set" ? "set" : "match"}
        />
      )}
      {error ? (
        <FieldError id={errorId}>{error}</FieldError>
      ) : (
        <FieldHint id={hintId}>{hint}</FieldHint>
      )}
    </div>
  );
}
