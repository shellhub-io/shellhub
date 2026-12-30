import { create } from "zustand";
import { persist } from "zustand/middleware";

interface MissionsState {
  done: Record<string, string[]>;
  hidden: Record<string, boolean>;
  remember: (tenant: string, ids: string[]) => void;
  setHidden: (tenant: string, hidden: boolean) => void;
}

/**
 * What this browser remembers of the friendly interface's missions, by tenant: the ones seen done,
 * which stay done once the session or the tag that proved them is gone, and whether the user hid
 * them.
 */
export const useMissionsStore = create<MissionsState>()(
  persist(
    (set) => ({
      done: {},
      hidden: {},
      remember: (tenant, ids) =>
        set((state) => {
          const known = state.done[tenant] ?? [];
          const fresh = ids.filter((id) => !known.includes(id));
          if (fresh.length === 0) return state;
          return { done: { ...state.done, [tenant]: [...known, ...fresh] } };
        }),
      setHidden: (tenant, hidden) =>
        set((state) => ({ hidden: { ...state.hidden, [tenant]: hidden } })),
    }),
    { name: "shellhub:missions" },
  ),
);
