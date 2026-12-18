import { useState, useRef, FormEvent } from "react";
import { useMutation, useQueries, useQuery } from "@tanstack/react-query";
import { paginatedQueryOptions } from "@/api/pagination";
import { fuzzyMatch } from "@/components/commandPalette/items";
import { propertyFilter, toBase64Json } from "@/utils/encoding";
import {
  useInvalidateByIds,
  DEVICE_ROW_QUERIES,
} from "@/hooks/useInvalidateQueries";
import {
  createTagMutation,
  deleteTagMutation,
  getTags,
  getTagsQueryKey,
  updateTagMutation,
} from "@/client";
import { apiErrorFields, isSdkError } from "../api/errors";
import { useResetOnOpen } from "../hooks/useResetOnOpen";
import Modal from "./common/Modal";
import ConfirmDialog from "./common/ConfirmDialog";
import {
  TagIcon,
  PlusIcon,
  XMarkIcon,
  PencilSquareIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Button, IconButton } from "@shellhub/design-system/primitives";
import PageLoader from "@/components/common/PageLoader";
import FormRootError from "@/components/common/fields/FormRootError";
import ObjectName from "@/components/common/ObjectName";
import { tagNameProblem } from "@/utils/tagName";

function deleteFailure(name: string, err: unknown) {
  const holders =
    isSdkError(err) && err.status === 409
      ? apiErrorFields(err).name
      : undefined;
  if (!holders) return `Failed to delete "${name}".`;

  return `"${name}" is held by ${holders}. Remove it from there before deleting the tag.`;
}

const TAG_PAGE = 100;
const MAX_TAG_PAGES = 10;

function tagPageOptions(page: number) {
  return paginatedQueryOptions(getTags, getTagsQueryKey, {
    query: {
      page,
      per_page: TAG_PAGE,
      filter: toBase64Json([propertyFilter("system", "bool", false)]),
    },
  });
}

function useEveryUserTag() {
  const first = useQuery(tagPageOptions(1));
  const pages = Math.min(
    Math.ceil((first.data?.totalCount ?? 0) / TAG_PAGE),
    MAX_TAG_PAGES,
  );
  const rest = useQueries({
    queries: Array.from({ length: Math.max(pages - 1, 0) }, (_, i) =>
      tagPageOptions(i + 2),
    ),
  });

  return {
    tags: [
      ...(first.data?.data ?? []),
      ...rest.flatMap((page) => page.data?.data ?? []),
    ],
    isLoading: first.isLoading,
  };
}

function searchTags<T extends { name: string }>(tags: T[], term: string): T[] {
  if (!term) return tags;
  const lower = term.toLowerCase();
  const contains = tags.filter((t) => t.name.toLowerCase().includes(lower));
  const fuzzy = tags.filter(
    (t) => !contains.includes(t) && fuzzyMatch(term, t.name),
  );
  return [...contains, ...fuzzy];
}

/**
 * Renames and deletes the namespace's tags. Both change every device carrying the tag, so the
 * callbacks let the page refresh what it is showing. It lists every user tag, reading past the
 * first page up to the namespace's limit of 1000, and the search narrows the list by fuzzy match,
 * names containing the search first.
 */
export default function ManageTagsModal({
  open,
  onClose,
  onTagRenamed,
  onTagDeleted,
}: {
  open: boolean;
  onClose: () => void;
  onTagRenamed?: (oldName: string, newName: string) => void;
  onTagDeleted?: (name: string) => void;
}) {
  const { tags, isLoading } = useEveryUserTag();
  const [search, setSearch] = useState("");
  const shownTags = searchTags(tags, search.trim());
  const invalidateTagged = useInvalidateByIds(...DEVICE_ROW_QUERIES, "getTags");
  const createTag = useMutation({
    ...createTagMutation(),
    onSuccess: invalidateTagged,
  });
  const invalidateWithColumns = useInvalidateByIds(
    ...DEVICE_ROW_QUERIES,
    "getTags",
    "getNamespace",
  );
  const updateTag = useMutation({
    ...updateTagMutation(),
    onSuccess: invalidateWithColumns,
  });
  const deleteTag = useMutation({
    ...deleteTagMutation(),
    onSuccess: invalidateWithColumns,
  });
  const [newName, setNewName] = useState("");
  const [editingTag, setEditingTag] = useState<string | null>(null);
  const [editName, setEditName] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [deletingTag, setDeletingTag] = useState<string | null>(null);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const skipBlurRef = useRef(false);

  useResetOnOpen(open, () => {
    setNewName("");
    setSearch("");
    setEditingTag(null);
    setError(null);
  });

  const newNameProblem = tagNameProblem(newName.trim());
  const newNameValid = newNameProblem === null;

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    if (!newNameValid) return;
    setSubmitting(true);
    setError(null);
    try {
      await createTag.mutateAsync({ body: { name: newName.trim() } });
      setNewName("");
    } catch (err: unknown) {
      if (isSdkError(err) && err.status === 409) {
        setError("A tag with this name already exists.");
      } else {
        setError("Failed to create tag.");
      }
    } finally {
      setSubmitting(false);
    }
  };

  const editNameTrimmed = editName.trim();
  const editNameProblem = tagNameProblem(editNameTrimmed);
  const editNameValid = editNameProblem === null;
  const editNameChanged = editingTag !== null && editNameTrimmed !== editingTag;

  const handleRename = async (currentName: string, fromBlur = false) => {
    if (!editNameTrimmed || editNameTrimmed === currentName) {
      setEditingTag(null);
      return;
    }
    if (!editNameValid) {
      if (fromBlur) setEditingTag(null);
      return;
    }
    setSubmitting(true);
    setError(null);
    try {
      await updateTag.mutateAsync({
        path: { name: currentName },
        body: { name: editNameTrimmed },
      });
      skipBlurRef.current = true;
      setEditName("");
      setEditingTag(null);
      onTagRenamed?.(currentName, editNameTrimmed);
    } catch {
      setError(`Failed to rename "${currentName}".`);
    } finally {
      setSubmitting(false);
    }
  };

  const handleDelete = async (name: string) => {
    setSubmitting(true);
    setDeleteError(null);
    try {
      await deleteTag.mutateAsync({ path: { name } });
      setDeletingTag(null);
      onTagDeleted?.(name);
    } catch (err: unknown) {
      setDeleteError(deleteFailure(name, err));
    } finally {
      setSubmitting(false);
    }
  };

  const openDelete = (name: string) => {
    setDeleteError(null);
    setDeletingTag(name);
  };

  return (
    <>
      <Modal
        open={open}
        onClose={onClose}
        icon={<TagIcon />}
        title="Manage tags"
        description={`Create, rename and delete the ${tags.length} tag${tags.length !== 1 ? "s" : ""} in this namespace.`}
        bodyClassName="flex flex-col overflow-hidden"
        footer={
          <Button variant="ghost" onClick={onClose}>
            Done
          </Button>
        }
      >
        <form
          onSubmit={(e) => void handleCreate(e)}
          className="px-6 py-3 border-b border-border shrink-0"
        >
          <div className="flex items-center gap-2">
            <input
              type="text"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              placeholder="Enter tag name..."
              className="flex-1 px-3 py-2 bg-card border border-border rounded-lg text-sm text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary/50 focus:ring-1 focus:ring-primary/20 transition-all"
            />
            <IconButton
              type="submit"
              variant="filled"
              size="lg"
              loading={submitting}
              disabled={!newNameValid}
              aria-label="Add tag"
            >
              <PlusIcon className="w-4 h-4" strokeWidth={2} />
            </IconButton>
          </div>
          {newName.trim() && !newNameValid && (
            <p className="mt-1.5 text-2xs text-text-muted">
              {newNameProblem?.hint}
            </p>
          )}
        </form>

        {error && (
          <div className="px-6 py-2 shrink-0">
            <div className="flex items-center justify-between gap-2">
              <FormRootError message={error} />
              <IconButton
                size="sm"
                aria-label="Dismiss error"
                onClick={() => setError(null)}
              >
                <XMarkIcon className="w-3.5 h-3.5" strokeWidth={2} />
              </IconButton>
            </div>
          </div>
        )}

        {tags.length > 0 && (
          <div className="px-6 pt-3 pb-2 shrink-0">
            <input
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search tags..."
              aria-label="Search tags"
              className="w-full px-3 py-1.5 bg-card border border-border rounded-lg text-xs text-text-primary placeholder:text-text-secondary focus:outline-none focus:border-primary/50 focus:ring-1 focus:ring-primary/20 transition-all"
            />
          </div>
        )}

        <div className="flex-auto min-h-0 overflow-y-auto">
          {isLoading && tags.length === 0 ? (
            <PageLoader label="Loading tags" padding="sm" />
          ) : tags.length === 0 ? (
            <div className="px-6 py-12 text-center">
              <TagIcon className="w-8 h-8 text-text-muted/30 mx-auto mb-3" />
              <p className="text-sm text-text-muted">No tags yet</p>
              <p className="text-2xs text-text-muted/60 mt-1">
                Create your first tag above.
              </p>
            </div>
          ) : shownTags.length === 0 ? (
            <p className="px-6 py-8 text-center text-sm text-text-muted">
              No tags match &ldquo;{search.trim()}&rdquo;.
            </p>
          ) : (
            <div className="divide-y divide-border/60">
              {shownTags.map((tag) => (
                <div
                  key={tag.name}
                  className="group flex items-center gap-2 px-6 py-2.5 hover:bg-hover-subtle transition-colors"
                >
                  {editingTag === tag.name ? (
                    <div className="flex-1">
                      <input
                        type="text"
                        value={editName}
                        onChange={(e) => setEditName(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter") {
                            skipBlurRef.current = true;
                            void handleRename(tag.name);
                          }
                          if (e.key === "Escape") {
                            skipBlurRef.current = true;
                            setEditName("");
                            setEditingTag(null);
                          }
                        }}
                        onBlur={() => {
                          if (skipBlurRef.current) {
                            skipBlurRef.current = false;
                            return;
                          }
                          void handleRename(tag.name, true);
                        }}

                        className={cn(
                          "w-full px-2.5 py-1 bg-card border rounded-md text-sm text-text-primary focus:outline-none focus:ring-1 transition-all",
                          editNameChanged && !editNameValid
                            ? "border-accent-red/50 focus:ring-accent-red/20"
                            : "border-primary/50 focus:ring-primary/20",
                        )}
                      />
                      {editNameChanged && !editNameValid && (
                        <p className="mt-1 text-2xs text-accent-red">
                          {editNameProblem?.hint}
                        </p>
                      )}
                    </div>
                  ) : (
                    <div className="flex-1 flex items-center gap-2 min-w-0">
                      <span className="inline-flex items-center gap-1.5 px-2 py-0.5 bg-primary/10 text-primary text-xs rounded-md font-medium">
                        <TagIcon className="w-3 h-3" strokeWidth={2} />
                        {tag.name}
                      </span>
                    </div>
                  )}
                  {editingTag !== tag.name && (
                    <div className="flex items-center gap-0.5 shrink-0">
                      <IconButton
                        variant="ghost"
                        title="Rename"
                        onClick={() => {
                          setEditingTag(tag.name);
                          setEditName(tag.name);
                        }}
                      >
                        <PencilSquareIcon className="w-3.5 h-3.5" />
                      </IconButton>
                      <IconButton
                        variant="danger"
                        title="Delete"
                        onClick={() => openDelete(tag.name)}
                      >
                        <TrashIcon className="w-3.5 h-3.5" />
                      </IconButton>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      </Modal>

      <ConfirmDialog
        open={!!deletingTag}
        onClose={() => setDeletingTag(null)}
        onConfirm={() => handleDelete(deletingTag!)}
        icon={<TrashIcon />}
        title="Delete tag"
        description={
          <>
            <ObjectName>{deletingTag}</ObjectName> comes off everything that
            carries it.
          </>
        }
        confirmLabel="Delete tag"
        errorMessage={deleteError}
      />
    </>
  );
}
