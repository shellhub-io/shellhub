import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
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

const NO_COLUMNS: string[] = [];
const NO_BUILTINS: BuiltinColumn[] = [];

interface DeviceColumnsState {
  byScope: Record<string, string[]>;
  hiddenByScope: Record<string, BuiltinColumn[]>;
  toggleBuiltin: (scope: string, column: BuiltinColumn) => void;
  show: (scope: string, tag: string) => void;
  hide: (scope: string, tag: string) => void;
  rename: (scope: string, oldName: string, newName: string) => void;
}

function scopeOf(userId: string | null, tenant: string | null) {
  return userId && tenant ? `${userId}:${tenant}` : null;
}

/**
 * The tag columns each user added to the device list, per namespace and in the order added, and
 * the built-in columns they hid, persisted in the browser like the recent devices store. show
 * ignores a tag already shown and a user tag past MAX_TAG_COLUMNS; a system tag always goes in.
 * toggleBuiltin hides a shown built-in column and shows a hidden one.
 */
export const useDeviceColumnsStore = create<DeviceColumnsState>()(
  persist(
    (set) => ({
      byScope: {},
      hiddenByScope: {},

      toggleBuiltin: (scope, column) =>
        set((state) => {
          const hidden = state.hiddenByScope[scope] ?? [];
          return {
            hiddenByScope: {
              ...state.hiddenByScope,
              [scope]: hidden.includes(column)
                ? hidden.filter((c) => c !== column)
                : [...hidden, column],
            },
          };
        }),

      show: (scope, tag) =>
        set((state) => {
          const current = state.byScope[scope] ?? [];
          if (
            current.includes(tag) ||
            (!isSystemTag(tag) && countedTagColumns(current) >= MAX_TAG_COLUMNS)
          )
            return state;
          return { byScope: { ...state.byScope, [scope]: [...current, tag] } };
        }),

      hide: (scope, tag) =>
        set((state) => ({
          byScope: {
            ...state.byScope,
            [scope]: (state.byScope[scope] ?? []).filter((t) => t !== tag),
          },
        })),

      rename: (scope, oldName, newName) =>
        set((state) => ({
          byScope: {
            ...state.byScope,
            [scope]: (state.byScope[scope] ?? []).map((t) =>
              t === oldName ? newName : t,
            ),
          },
        })),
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
 * The signed-in user's tag columns and hidden built-in columns in the current namespace, and the
 * edits on them. Every edit is a no-op while no user or namespace is set.
 */
export function useDeviceColumns() {
  const scope = useAuthStore((s) => scopeOf(s.userId, s.tenant));
  const columns = useDeviceColumnsStore((s) =>
    scope ? (s.byScope[scope] ?? NO_COLUMNS) : NO_COLUMNS,
  );
  const hiddenBuiltins = useDeviceColumnsStore((s) =>
    scope ? (s.hiddenByScope[scope] ?? NO_BUILTINS) : NO_BUILTINS,
  );
  const { show, hide, rename, toggleBuiltin } =
    useDeviceColumnsStore.getState();

  return {
    columns,
    hiddenBuiltins,
    toggleBuiltin: (column: BuiltinColumn) => {
      if (scope) toggleBuiltin(scope, column);
    },
    show: (tag: string) => {
      if (scope) show(scope, tag);
    },
    hide: (tag: string) => {
      if (scope) hide(scope, tag);
    },
    rename: (oldName: string, newName: string) => {
      if (scope) rename(scope, oldName, newName);
    },
  };
}
