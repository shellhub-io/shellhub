import { useSearchParams } from "react-router-dom";
import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { tagField } from "@/utils/deviceTags";
import { isSystemTag } from "@/utils/systemTags";
import { useAuthStore } from "./authStore";

/** The most user tag columns the device list shows at once. System tag columns do not count. */
export const MAX_TAG_COLUMNS = 5;

/** How many of columns count against MAX_TAG_COLUMNS: the ones naming a user tag. */
export function countedTagColumns(columns: readonly string[]): number {
  return columns.filter((tag) => !isSystemTag(tag)).length;
}

/** The device list's columns a user may hide, in the order the list shows them. */
export const OPTIONAL_BUILTIN_COLUMNS = [
  { key: "sshid", label: "SSHID" },
  { key: "os", label: "Operating System" },
  { key: "tags", label: "Tags" },
  { key: "last_seen", label: "Last Seen" },
] as const;

/** The key of a column in OPTIONAL_BUILTIN_COLUMNS. */
export type BuiltinColumn = (typeof OPTIONAL_BUILTIN_COLUMNS)[number]["key"];

/** The key and header OPTIONAL_BUILTIN_COLUMNS gives key, so the list and Columns menu agree. */
export function optionalColumn(key: BuiltinColumn) {
  const header =
    OPTIONAL_BUILTIN_COLUMNS.find((column) => column.key === key)?.label ?? key;
  return { key, header };
}

/** The most columns a namespace default holds, as the server bounds it. */
export const MAX_DEFAULT_COLUMNS = 10;

/** The longest column key a namespace default holds, as the server bounds it. */
export const MAX_COLUMN_KEY_LENGTH = 128;

/** The URL search parameter carrying a shared view's columns, as comma-separated column keys. */
export const COLUMNS_PARAM = "columns";

/** The tag columns a device list shows, in order, and the built-in columns it hides. */
export interface ColumnView {
  tags: string[];
  hidden: BuiltinColumn[];
}

/** Where the shown columns come from. Each one wins over those after it. */
export type ColumnSource = "url" | "user" | "namespace" | "builtin";

const NO_COLUMNS: string[] = [];
const NO_BUILTINS: BuiltinColumn[] = [];
const BUILTIN_VIEW: ColumnView = { tags: NO_COLUMNS, hidden: NO_BUILTINS };

/**
 * The column keys view is shared and saved as: the built-in columns it shows, by ID, then a
 * `tag:<name>` key per tag column, in order.
 */
export function columnKeys(view: ColumnView): string[] {
  return [
    ...OPTIONAL_BUILTIN_COLUMNS.filter(({ key }) => !view.hidden.includes(key)).map(
      ({ key }) => key,
    ),
    ...view.tags.map(tagField),
  ];
}

/**
 * The view column keys describe. A built-in column missing from keys is hidden. A key that is
 * neither a built-in ID nor `tag:<name>` is ignored, as is a repeated tag and a user tag past
 * MAX_TAG_COLUMNS, since keys may come from a link anyone can write.
 */
export function columnViewOf(keys: readonly string[]): ColumnView {
  const tags = keys.reduce<string[]>((shown, key) => {
    const tag = key.startsWith("tag:") ? key.slice("tag:".length) : "";
    return tag ? showTag(shown, tag) : shown;
  }, []);
  const hidden = OPTIONAL_BUILTIN_COLUMNS.map(({ key }) => key).filter(
    (key) => !keys.includes(key),
  );
  return { tags, hidden };
}

function showTag(tags: string[], tag: string): string[] {
  if (
    tags.includes(tag) ||
    (!isSystemTag(tag) && countedTagColumns(tags) >= MAX_TAG_COLUMNS)
  )
    return tags;
  return [...tags, tag];
}

function hideTag(tags: string[], tag: string): string[] {
  return tags.filter((t) => t !== tag);
}

function renameTag(tags: string[], oldName: string, newName: string): string[] {
  return tags.map((t) => (t === oldName ? newName : t));
}

function toggleHidden(
  hidden: BuiltinColumn[],
  column: BuiltinColumn,
): BuiltinColumn[] {
  return hidden.includes(column)
    ? hidden.filter((c) => c !== column)
    : [...hidden, column];
}

interface DeviceColumnsState {
  byScope: Record<string, string[]>;
  hiddenByScope: Record<string, BuiltinColumn[]>;
  toggleBuiltin: (scope: string, column: BuiltinColumn) => void;
  show: (scope: string, tag: string) => void;
  hide: (scope: string, tag: string) => void;
  rename: (scope: string, oldName: string, newName: string) => void;
  seed: (scope: string, view: ColumnView) => void;
  reset: (scope: string) => void;
}

function scopeOf(userId: string | null, tenant: string | null) {
  return userId && tenant ? `${userId}:${tenant}` : null;
}

/**
 * The tag columns each user added to the device list, per namespace and in the order added, and
 * the built-in columns they hid, persisted in the browser like the recent devices store. show
 * ignores a tag already shown and a user tag past MAX_TAG_COLUMNS; a system tag always goes in.
 * toggleBuiltin hides a shown built-in column and shows a hidden one. seed stores view as the
 * user's choice where they have made none, and reset forgets their choice.
 */
export const useDeviceColumnsStore = create<DeviceColumnsState>()(
  persist(
    (set) => ({
      byScope: {},
      hiddenByScope: {},

      toggleBuiltin: (scope, column) =>
        set((state) => ({
          hiddenByScope: {
            ...state.hiddenByScope,
            [scope]: toggleHidden(state.hiddenByScope[scope] ?? [], column),
          },
        })),

      show: (scope, tag) =>
        set((state) => {
          const current = state.byScope[scope] ?? [];
          const next = showTag(current, tag);
          if (next === current) return state;
          return { byScope: { ...state.byScope, [scope]: next } };
        }),

      hide: (scope, tag) =>
        set((state) => ({
          byScope: {
            ...state.byScope,
            [scope]: hideTag(state.byScope[scope] ?? [], tag),
          },
        })),

      rename: (scope, oldName, newName) =>
        set((state) => {
          const current = state.byScope[scope];
          if (!current) return state;
          return {
            byScope: {
              ...state.byScope,
              [scope]: renameTag(current, oldName, newName),
            },
          };
        }),

      seed: (scope, view) =>
        set((state) => ({
          byScope: { [scope]: view.tags, ...state.byScope },
          hiddenByScope: { [scope]: view.hidden, ...state.hiddenByScope },
        })),

      reset: (scope) =>
        set((state) => {
          const { [scope]: _tags, ...byScope } = state.byScope;
          const { [scope]: _hidden, ...hiddenByScope } = state.hiddenByScope;
          return { byScope, hiddenByScope };
        }),
    }),
    {
      name: "shellhub:device-columns",
      version: 1,
      storage: createJSONStorage(() => localStorage),
      partialize: (state) => ({
        byScope: state.byScope,
        hiddenByScope: state.hiddenByScope,
      }),
    },
  ),
);

/**
 * The device list's columns in the current namespace and the edits on them. The columns come from
 * the first of: the URL's COLUMNS_PARAM, the signed-in user's choice in this namespace, the
 * namespace's device_list_columns, and the built-in default of every built-in column and no tag
 * column. source says which.
 *
 * An edit on a view from the URL rewrites the URL. Any other edit goes to the user's choice,
 * seeded with the shown view first, so hiding one namespace default column keeps the others.
 * rename also moves the column in the user's choice when the view comes from the URL, and does
 * nothing to the namespace default, which the server renames. show drops the columns in dropping
 * before it adds tag, in one edit. reset drops the URL's view, or else
 * the user's choice. Every edit on the user's choice is a no-op while no user or namespace is set.
 */
export function useDeviceColumns() {
  const scope = useAuthStore((s) => scopeOf(s.userId, s.tenant));
  const [searchParams, setSearchParams] = useSearchParams();
  const { namespace } = useCurrentNamespace();
  const storedTags = useDeviceColumnsStore((s) =>
    scope ? s.byScope[scope] : undefined,
  );
  const storedHidden = useDeviceColumnsStore((s) =>
    scope ? s.hiddenByScope[scope] : undefined,
  );
  const { show, hide, rename, toggleBuiltin, seed, reset } =
    useDeviceColumnsStore.getState();

  const shared = searchParams.get(COLUMNS_PARAM);
  const namespaceKeys = namespace?.settings?.device_list_columns ?? [];
  const source: ColumnSource =
    shared !== null
      ? "url"
      : storedTags || storedHidden
        ? "user"
        : namespaceKeys.length > 0
          ? "namespace"
          : "builtin";
  const view = ((): ColumnView => {
    switch (source) {
      case "url":
        return columnViewOf((shared ?? "").split(","));
      case "user":
        return {
          tags: storedTags ?? NO_COLUMNS,
          hidden: storedHidden ?? NO_BUILTINS,
        };
      case "namespace":
        return columnViewOf(namespaceKeys);
      default:
        return BUILTIN_VIEW;
    }
  })();

  const writeUrl = (next: ColumnView | null) =>
    setSearchParams(
      (prev) => {
        const params = new URLSearchParams(prev);
        if (next) params.set(COLUMNS_PARAM, columnKeys(next).join(","));
        else params.delete(COLUMNS_PARAM);
        return params;
      },
      { replace: true },
    );

  const edit = (
    change: (view: ColumnView) => ColumnView,
    store: (scope: string) => void,
  ) => {
    if (source === "url") {
      writeUrl(change(view));
      return;
    }
    if (!scope) return;
    if (source !== "user") seed(scope, view);
    store(scope);
  };

  return {
    columns: view.tags,
    hiddenBuiltins: view.hidden,
    source,
    toggleBuiltin: (column: BuiltinColumn) =>
      edit(
        (v) => ({ ...v, hidden: toggleHidden(v.hidden, column) }),
        (s) => toggleBuiltin(s, column),
      ),
    show: (tag: string, dropping: readonly string[] = []) =>
      edit(
        (v) => ({
          ...v,
          tags: showTag(
            v.tags.filter((t) => !dropping.includes(t)),
            tag,
          ),
        }),
        (s) => {
          for (const gone of dropping) hide(s, gone);
          show(s, tag);
        },
      ),
    hide: (tag: string) =>
      edit(
        (v) => ({ ...v, tags: hideTag(v.tags, tag) }),
        (s) => hide(s, tag),
      ),
    rename: (oldName: string, newName: string) => {
      if (scope) rename(scope, oldName, newName);
      if (source === "url")
        writeUrl({ ...view, tags: renameTag(view.tags, oldName, newName) });
    },
    reset: () => {
      if (source === "url") writeUrl(null);
      else if (scope) reset(scope);
    },
  };
}
