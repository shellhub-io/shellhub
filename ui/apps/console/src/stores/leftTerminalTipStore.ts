import { create } from "zustand";

const STORAGE_KEY = "leftTerminalTipLearned";

function readLearned(): boolean {
  try {
    return localStorage.getItem(STORAGE_KEY) === "true";
  } catch {
    return false;
  }
}

function storeLearned() {
  try {
    localStorage.setItem(STORAGE_KEY, "true");
  } catch {
    return;
  }
}

interface LeftTerminalTipState {
  learned: boolean;
  learn: () => void;
}

/**
 * Whether this browser's user already knows that a terminal they leave stays open. learn is for
 * good, so the tip that says it is not shown again in this browser.
 */
export const useLeftTerminalTipStore = create<LeftTerminalTipState>((set) => ({
  learned: readLearned(),
  learn: () => {
    storeLearned();
    set({ learned: true });
  },
}));
