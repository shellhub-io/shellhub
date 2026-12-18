import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import { useAuthStore } from "./authStore";

/** The most tag columns the device list shows at once. */
export const MAX_TAG_COLUMNS = 5;

const NO_COLUMNS: string[] = [];

interface DeviceColumnsState {
  byScope: Record<string, string[]>;
  show: (scope: string, tag: string) => void;
  hide: (scope: string, tag: string) => void;
  rename: (scope: string, oldName: string, newName: string) => void;
}

function scopeOf(userId: string | null, tenant: string | null) {
  return userId && tenant ? `${userId}:${tenant}` : null;
}

/**
 * The tag columns each user added to the device list, per namespace and in the order added,
 * persisted in the browser like the recent devices store. show ignores a tag already shown and a
 * sixth tag.
 */
export const useDeviceColumnsStore = create<DeviceColumnsState>()(
  persist(
    (set) => ({
      byScope: {},

      show: (scope, tag) =>
        set((state) => {
          const current = state.byScope[scope] ?? [];
          if (current.includes(tag) || current.length >= MAX_TAG_COLUMNS)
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
      partialize: (state) => ({ byScope: state.byScope }),
    },
  ),
);

/**
 * The signed-in user's tag columns in the current namespace, and the edits on them. Every edit is a
 * no-op while no user or namespace is set.
 */
export function useDeviceColumns() {
  const scope = useAuthStore((s) => scopeOf(s.userId, s.tenant));
  const columns = useDeviceColumnsStore((s) =>
    scope ? (s.byScope[scope] ?? NO_COLUMNS) : NO_COLUMNS,
  );
  const { show, hide, rename } = useDeviceColumnsStore.getState();

  return {
    columns,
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
