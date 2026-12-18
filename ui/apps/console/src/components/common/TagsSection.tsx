import { useRef, useState } from "react";
import { TagIcon, XMarkIcon, PlusIcon } from "@heroicons/react/24/outline";
import { Dropdown, IconButton } from "@shellhub/design-system/primitives";
import { isSdkError } from "@/api/errors";
import { useTags } from "@/hooks/useTagRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import { LABEL_BASE } from "@/utils/styles";
import { isDeviceLabelTag } from "@/utils/systemTags";
import {
  attachableTagProblem,
  tagLimitMessage,
  tagNameProblem,
} from "@/utils/tagName";

const MAX_VALUE_LENGTH = 256;

const INPUT_CLASS =
  "px-2.5 py-1 bg-card border border-border rounded-md text-xs text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary/40 transition-all";

interface TagPath {
  path: { uid: string; name: string };
}

interface TagsSectionProps {
  uid: string;
  tags: string[];
  values?: Record<string, string>;
  addTag: (opts: TagPath) => Promise<unknown>;
  removeTag: (opts: TagPath) => Promise<unknown>;
  setValue?: (opts: TagPath & { value: string | null }) => Promise<unknown>;
}

/**
 * The tags block on a detail page: every tag as a chip, a tag with a value showing it after its
 * name. setValue turns on the value input and lets a click on a value edit it in place: Enter
 * saves, Escape or leaving the field cancels, and saving an empty value sets null, which leaves a
 * plain tag. Without setValue a value is shown as text. Adding a tag the entity already carries
 * only goes through when a value is typed, and replaces that tag's value. With setValue, picking
 * a suggestion or the Create option fills the name in and moves to the value input, where Enter or
 * the add button adds the tag, with the value or without one. A pick adds the tag at once without
 * setValue, or when a value is already typed. A label the device reports, under
 * device.shellhub.io/, is read-only: its value cannot be edited and its chip has no remove button.
 */
export default function TagsSection({
  uid,
  tags,
  values = {},
  addTag,
  removeTag,
  setValue,
}: TagsSectionProps) {
  const canEditTags = useHasPermission(["TagCreate", "TagDelete"]);
  const { tags: tagObjects, isComplete, isLoading } = useTags();
  const allTags = tagObjects.map((t) => t.name);
  const [input, setInput] = useState("");
  const [valueInput, setValueInput] = useState("");
  const [adding, setAdding] = useState(false);
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [draft, setDraft] = useState("");
  const valueRef = useRef<HTMLInputElement>(null);

  const validate = (tag: string, value: string): string | null => {
    if (tags.includes(tag) && !value) return "This tag is already added.";
    return (
      attachableTagProblem(tag, allTags, isComplete || isLoading)?.hint ?? null
    );
  };

  const handleAdd = async (name: string) => {
    const tag = name.trim();
    const value = valueInput.trim();
    if (!tag || adding) return;

    const validationError = validate(tag, value);
    if (validationError) {
      setError(validationError);
      return;
    }
    setError(null);

    setAdding(true);
    try {
      if (value && setValue)
        await setValue({ path: { uid, name: tag }, value });
      else await addTag({ path: { uid, name: tag } });
      setInput("");
      setValueInput("");
      setOpen(false);
    } catch (e) {
      const status = isSdkError(e) ? e.status : undefined;
      const limit = tagLimitMessage(e);
      if (limit) setError(limit);
      else if (status === 403)
        setError("You don't have permission to add tags.");
      else if (status === 400) setError(`"${tag}" is not a valid tag name.`);
      else setError("Failed to add tag.");
    }
    setAdding(false);
  };

  const startEditing = (tag: string) => {
    setError(null);
    setDraft(values[tag]);
    setEditing(tag);
  };

  const handleSaveValue = async (tag: string) => {
    setEditing(null);
    if (!setValue) return;
    const value = draft.trim();
    if (value === values[tag]) return;
    try {
      await setValue({ path: { uid, name: tag }, value: value || null });
    } catch (e) {
      const status = isSdkError(e) ? e.status : undefined;
      if (status === 403) setError("You don't have permission to edit tags.");
      else setError(`Failed to change the value of "${tag}".`);
    }
  };

  const handleRemove = async (tag: string) => {
    setError(null);
    try {
      await removeTag({ path: { uid, name: tag } });
    } catch (e) {
      const status = isSdkError(e) ? e.status : undefined;
      if (status === 403) setError("You don't have permission to remove tags.");
      else setError(`Failed to remove "${tag}".`);
    }
  };

  const pick = (name: string) => {
    if (!setValue || valueInput.trim()) {
      void handleAdd(name);
      return;
    }
    setInput(name);
    setError(null);
    setOpen(false);
    valueRef.current?.focus();
  };

  const trimmed = input.trim();
  const suggestions = allTags.filter(
    (t) =>
      (!tags.includes(t) || !!setValue) &&
      t.toLowerCase().includes(trimmed.toLowerCase()),
  );
  const isNew = tagNameProblem(trimmed) === null && !allTags.includes(trimmed);

  const options = [
    ...suggestions.map((name) => ({ value: name, isCreate: false })),
    ...(isNew ? [{ value: trimmed, isCreate: true }] : []),
  ];
  const showDropdown = open && trimmed.length > 0 && options.length > 0;

  return (
    <div>
      <h3 className={LABEL_BASE + " mb-2"}>Tags</h3>
      <div className="flex flex-wrap items-center gap-2">
        {tags.map((tag) => {
          const reportedByDevice = isDeviceLabelTag(tag);
          return (
            <span
              key={tag}
              title={
                reportedByDevice
                  ? "Reported by the device. Only its agent can change it."
                  : undefined
              }
              className="inline-flex items-center gap-1.5 px-2.5 py-1 bg-primary/10 text-primary text-xs rounded-md font-medium max-w-full"
            >
              <TagIcon className="w-3 h-3 shrink-0" strokeWidth={2} />
              {Object.hasOwn(values, tag) ? (
                <>
                  <span className="shrink-0">{tag}:</span>
                  <TagValue
                    tag={tag}
                    value={values[tag]}
                    editable={canEditTags && !!setValue && !reportedByDevice}
                    editing={editing === tag}
                    draft={draft}
                    onDraftChange={setDraft}
                    onEdit={() => startEditing(tag)}
                    onSave={() => void handleSaveValue(tag)}
                    onCancel={() => setEditing(null)}
                  />
                </>
              ) : (
                tag
              )}
              {canEditTags && !reportedByDevice && (
                <button
                  type="button"
                  onClick={() => void handleRemove(tag)}
                  aria-label={`Remove tag ${tag}`}
                  className="shrink-0 hover:text-white transition-colors"
                >
                  <XMarkIcon className="w-3 h-3" strokeWidth={2} />
                </button>
              )}
            </span>
          );
        })}
        {canEditTags && (
          <div className="flex items-center gap-1.5">
            <Dropdown
              mode="combobox"
              open={showDropdown}
              onOpenChange={(v) => setOpen(v)}
            >
              <Dropdown.Input
                value={input}
                onChange={(val) => {
                  setInput(val);
                  setError(null);
                  setOpen(true);
                }}
                onFocus={() => setOpen(true)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.defaultPrevented) {
                    e.preventDefault();
                    void handleAdd(input);
                  }
                }}
                placeholder="Search or create tag..."
                aria-label="New tag"
                className={`w-44 ${INPUT_CLASS}`}
              />
              <Dropdown.Panel className="w-44 max-h-[140px] divide-y divide-border/60">
                {options.map((opt) => (
                  <Dropdown.Item
                    key={opt.isCreate ? "__create__" : opt.value}
                    label={opt.value}
                    onSelect={() => pick(opt.value)}
                    closeOnSelect={false}
                    variant={opt.isCreate ? "create" : "default"}
                    className="px-2.5 py-1.5 text-2xs gap-1.5"
                  >
                    {opt.isCreate ? (
                      <PlusIcon
                        className="w-2.5 h-2.5 shrink-0"
                        strokeWidth={2}
                      />
                    ) : (
                      <TagIcon
                        className="w-2.5 h-2.5 text-primary shrink-0"
                        strokeWidth={2}
                      />
                    )}
                    {opt.isCreate ? (
                      <>Create &ldquo;{opt.value}&rdquo;</>
                    ) : (
                      opt.value
                    )}
                  </Dropdown.Item>
                ))}
              </Dropdown.Panel>
            </Dropdown>
            {setValue && (
              <input
                ref={valueRef}
                type="text"
                value={valueInput}
                maxLength={MAX_VALUE_LENGTH}
                onChange={(e) => {
                  setValueInput(e.target.value);
                  setError(null);
                }}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    void handleAdd(input);
                  }
                }}
                placeholder="value (optional)"
                aria-label="Tag value"
                className={`w-32 ${INPUT_CLASS}`}
              />
            )}
            <IconButton
              variant="primary"
              size="sm"
              disabled={adding || !trimmed}
              aria-label="Add tag"
              onClick={() => void handleAdd(input)}
            >
              <PlusIcon className="w-4 h-4" strokeWidth={2} />
            </IconButton>
          </div>
        )}
      </div>
      {error && (
        <p role="alert" className="text-2xs text-accent-red mt-1.5">
          {error}
        </p>
      )}
    </div>
  );
}

function TagValue({
  tag,
  value,
  editable,
  editing,
  draft,
  onDraftChange,
  onEdit,
  onSave,
  onCancel,
}: {
  tag: string;
  value: string;
  editable: boolean;
  editing: boolean;
  draft: string;
  onDraftChange: (draft: string) => void;
  onEdit: () => void;
  onSave: () => void;
  onCancel: () => void;
}) {
  if (editing) {
    return (
      <input
        type="text"
        ref={(field) => field?.focus()}
        value={draft}
        maxLength={MAX_VALUE_LENGTH}
        aria-label={`Value of ${tag}`}
        onChange={(e) => onDraftChange(e.target.value)}
        onBlur={onCancel}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            onSave();
          } else if (e.key === "Escape") {
            e.preventDefault();
            onCancel();
          }
        }}
        className="w-32 px-1.5 py-0 bg-card border border-primary/40 rounded text-xs text-text-primary focus:outline-none"
      />
    );
  }
  if (!editable) {
    return <span className="text-text-primary truncate">{value}</span>;
  }
  return (
    <button
      type="button"
      onClick={onEdit}
      aria-label={`Edit the value of ${tag}`}
      title="Click to edit"
      className="text-text-primary truncate max-w-[16rem] rounded-sm hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary/50"
    >
      {value}
    </button>
  );
}
