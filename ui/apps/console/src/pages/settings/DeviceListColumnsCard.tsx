import { useState } from "react";
import { ViewColumnsIcon } from "@heroicons/react/24/outline";
import { Button, Checkbox } from "@shellhub/design-system/primitives";
import type { Namespace } from "@/client";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useEditNamespace } from "@/hooks/useNamespaceRequests";
import { useSettingSave } from "@/hooks/useSettingSave";
import SavedMark from "@/components/settings/SavedMark";
import TagsSelector from "@/components/common/fields/TagsSelector";
import {
  columnKeys,
  columnViewOf,
  MAX_COLUMN_KEY_LENGTH,
  MAX_DEFAULT_COLUMNS,
  MAX_TAG_COLUMNS,
  OPTIONAL_BUILTIN_COLUMNS,
  type BuiltinColumn,
  type ColumnView,
} from "@/stores/deviceColumnsStore";
import { tagOfField } from "@/utils/deviceTags";
import { isSystemTag, SYSTEM_TAGS, tagDisplayName } from "@/utils/systemTags";

const GROUP_LABEL =
  "text-2xs font-mono font-semibold uppercase tracking-label text-text-muted";

const BUILTIN_VIEW: ColumnView = { tags: [], hidden: [] };

function Toggle({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: () => void;
}) {
  return (
    <label className="flex items-center gap-2 text-xs text-text-primary cursor-pointer">
      <Checkbox checked={checked} onChange={onChange} />
      {label}
    </label>
  );
}

function columnLabel(key: string): string {
  const builtin = OPTIONAL_BUILTIN_COLUMNS.find((c) => c.key === key);
  if (builtin) return builtin.label;
  const tag = tagOfField(key);
  if (tag === null) return key;
  return isSystemTag(tag) ? tagDisplayName(tag) : tag;
}

/**
 * The namespace's default device list columns: the columns every member sees on the Devices page
 * until they pick their own, from their own choice or a shared link. A member with NamespaceUpdate
 * picks the built-in columns, the device facts and up to MAX_TAG_COLUMNS tag columns, then saves
 * them. Saving is refused past MAX_DEFAULT_COLUMNS columns, for a key past MAX_COLUMN_KEY_LENGTH
 * characters and for no column at all, since the API reads an empty list as no default. Reset
 * drops the namespace default, so members see the built-in columns. Anyone else sees the default
 * read-only.
 */
export default function DeviceListColumnsCard({ ns }: { ns: Namespace }) {
  const canEdit = useHasPermission("NamespaceUpdate");
  const editNs = useEditNamespace();
  const { error, saved, run } = useSettingSave(
    "Couldn't save the default columns. Try again.",
  );
  const [draft, setDraft] = useState<ColumnView | null>(null);

  const savedKeys = ns.settings?.device_list_columns ?? [];
  const savedView =
    savedKeys.length > 0 ? columnViewOf(savedKeys) : BUILTIN_VIEW;
  const view = draft ?? savedView;
  const keys = columnKeys(view);
  const userTags = view.tags.filter((tag) => !isSystemTag(tag));
  const facts: string[] = view.tags.filter((tag) => isSystemTag(tag));
  const changed =
    draft !== null && keys.join(",") !== columnKeys(savedView).join(",");
  const tooMany = keys.length > MAX_DEFAULT_COLUMNS;
  const tooLong = keys.some((key) => key.length > MAX_COLUMN_KEY_LENGTH);
  const empty = keys.length === 0;

  const save = (columns: string[]) =>
    run(async () => {
      await editNs.mutateAsync({
        path: { tenant: ns.tenant_id },
        body: { settings: { device_list_columns: columns } },
      });
      setDraft(null);
    });

  const toggleBuiltin = (key: BuiltinColumn) =>
    setDraft({
      ...view,
      hidden: view.hidden.includes(key)
        ? view.hidden.filter((k) => k !== key)
        : [...view.hidden, key],
    });

  const toggleFact = (tag: string) =>
    setDraft({
      ...view,
      tags: facts.includes(tag)
        ? view.tags.filter((t) => t !== tag)
        : [...view.tags, tag],
    });

  return (
    <div
      role="group"
      aria-label="Device list columns"
      className="px-5 py-4 rounded-xl border border-border bg-card"
    >
      <div className="flex gap-3.5">
        <span
          aria-hidden="true"
          className="grid place-items-center w-9 h-9 shrink-0 rounded-lg border bg-primary/10 border-primary/20 text-primary"
        >
          <ViewColumnsIcon className="w-[18px] h-[18px]" />
        </span>
        <div className="min-w-0 flex-1">
          <p className="flex items-center gap-2 text-sm font-semibold text-text-primary">
            Device list columns
            {saved && <SavedMark />}
          </p>
          <p className="mt-1 max-w-md text-xs text-text-muted leading-relaxed">
            The columns every member sees on the Devices page until they pick
            their own. A member&apos;s own choice, or a shared link, still wins.
          </p>

          {!canEdit ? (
            <p className="mt-3 text-xs text-text-secondary">
              {savedKeys.length > 0
                ? savedKeys.map(columnLabel).join(", ")
                : "None set. Members see the built-in columns."}
            </p>
          ) : (
            <div className="mt-4 space-y-4">
              <div>
                <p className={GROUP_LABEL}>Built-in</p>
                <div className="mt-2 grid grid-cols-2 gap-2">
                  {OPTIONAL_BUILTIN_COLUMNS.map(({ key, label }) => (
                    <Toggle
                      key={key}
                      label={label}
                      checked={!view.hidden.includes(key)}
                      onChange={() => toggleBuiltin(key)}
                    />
                  ))}
                </div>
              </div>

              <div>
                <p className={GROUP_LABEL}>Device facts</p>
                <div className="mt-2 grid grid-cols-2 gap-2">
                  {SYSTEM_TAGS.map((tag) => (
                    <Toggle
                      key={tag}
                      label={tagDisplayName(tag)}
                      checked={facts.includes(tag)}
                      onChange={() => toggleFact(tag)}
                    />
                  ))}
                </div>
              </div>

              <div>
                <p className={GROUP_LABEL}>Tags</p>
                <div className="mt-2">
                  <TagsSelector
                    id="default-tag-columns"
                    label="Tag columns"
                    selected={userTags}
                    onChange={(tags) =>
                      setDraft({ ...view, tags: [...tags, ...facts] })
                    }
                    max={MAX_TAG_COLUMNS}
                    withDeviceLabels
                    hint={`Up to ${MAX_TAG_COLUMNS} tag columns, shown in the order picked.`}
                  />
                </div>
              </div>

              {(tooMany || tooLong || (changed && empty)) && (
                <p role="alert" className="text-2xs text-accent-red">
                  {tooMany
                    ? `A default holds up to ${MAX_DEFAULT_COLUMNS} columns; this one has ${keys.length}.`
                    : tooLong
                      ? "A tag name here is too long to save as a default column."
                      : "Pick at least one column, or reset to the built-in columns."}
                </p>
              )}
              {error && (
                <p role="alert" className="text-2xs text-accent-red">
                  {error}
                </p>
              )}

              <div className="flex flex-wrap items-center gap-2">
                <Button
                  size="sm"
                  disabled={
                    !changed || empty || tooMany || tooLong || editNs.isPending
                  }
                  onClick={() => void save(keys)}
                >
                  Save columns
                </Button>
                {changed && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => setDraft(null)}
                  >
                    Discard
                  </Button>
                )}
                {!changed && savedKeys.length > 0 && (
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={editNs.isPending}
                    onClick={() => void save([])}
                  >
                    Reset to built-in columns
                  </Button>
                )}
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
