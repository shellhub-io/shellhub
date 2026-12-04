import { create } from "zustand";

type PaletteView = "picker" | "palette" | "connect" | "resume";

interface CommandPaletteState {
  view: PaletteView | null;
  show: (view: PaletteView) => void;
  close: () => void;
}

/**
 * Shared open-state for the palette surfaces: the new-tab picker, the command palette, the
 * connect form and the Resume dialog. Showing one closes whichever was open, so only one surface
 * is open at a time. Ephemeral
 * by design: each surface resets on every open, so there is nothing to persist.
 */
export const useCommandPaletteStore = create<CommandPaletteState>((set) => ({
  view: null,
  show: (view) => set({ view }),
  close: () => set({ view: null }),
}));
