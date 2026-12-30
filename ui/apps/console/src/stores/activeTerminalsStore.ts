import { create } from "zustand";

/**
 * The fewest active terminals the list can be set to; it cannot be turned off.
 */
export const MIN_ACTIVE_TERMINALS = 1;

/**
 * The most active terminals the list can be set to, so it does not push the sidebar's links away.
 */
export const MAX_ACTIVE_TERMINALS = 20;

const DEFAULT_ACTIVE_TERMINALS = 5;

const STORAGE_KEY = "activeTerminalsShown";

function readLimit(): number {
  try {
    const stored = Number(localStorage.getItem(STORAGE_KEY));
    return Number.isInteger(stored) &&
      stored >= MIN_ACTIVE_TERMINALS &&
      stored <= MAX_ACTIVE_TERMINALS
      ? stored
      : DEFAULT_ACTIVE_TERMINALS;
  } catch {
    return DEFAULT_ACTIVE_TERMINALS;
  }
}

function storeLimit(limit: number) {
  try {
    localStorage.setItem(STORAGE_KEY, String(limit));
  } catch {
    return;
  }
}

interface ActiveTerminalsState {
  limit: number;
  setLimit: (limit: number) => void;
}

/**
 * How many active terminals the friendly interface lists before folding the rest into a link,
 * remembered in this browser. setLimit does not clamp; the caller keeps it between
 * MIN_ACTIVE_TERMINALS and MAX_ACTIVE_TERMINALS, and a stored value outside them reads as the
 * default.
 */
export const useActiveTerminalsStore = create<ActiveTerminalsState>((set) => ({
  limit: readLimit(),
  setLimit: (limit) => {
    storeLimit(limit);
    set({ limit });
  },
}));
