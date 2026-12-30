import { create } from "zustand";

/**
 * The interfaces in the order the Appearance settings offer them, with the label each shows.
 */
export const INTERFACES = [
  { value: "classic", label: "Classic" },
  { value: "friendly", label: "Friendly" },
] as const;

/**
 * Which shell and screens the console draws: classic is the tabbed workspace, friendly the roomier
 * one with its own home, devices and sessions. Derived from INTERFACES, so an interface cannot
 * exist without its tile.
 */
export type ConsoleInterface = (typeof INTERFACES)[number]["value"];

const STORAGE_KEY = "consoleInterface";

function readInterface(): ConsoleInterface {
  try {
    return localStorage.getItem(STORAGE_KEY) === "friendly"
      ? "friendly"
      : "classic";
  } catch {
    return "classic";
  }
}

function storeInterface(value: ConsoleInterface) {
  try {
    if (value === "classic") localStorage.removeItem(STORAGE_KEY);
    else localStorage.setItem(STORAGE_KEY, value);
  } catch {
    return;
  }
}

function applyInterface(value: ConsoleInterface) {
  document.documentElement.classList.toggle("friendly", value === "friendly");
}

interface InterfaceState {
  current: ConsoleInterface;
  setInterface: (value: ConsoleInterface) => void;
}

/**
 * The interface this browser uses, classic until the user picks another. Setting it writes the
 * class onto <html> as well as persisting the choice, because friendly.css restyles the shared
 * tokens from that class.
 */
export const useInterfaceStore = create<InterfaceState>((set) => ({
  current: readInterface(),
  setInterface: (value) => {
    storeInterface(value);
    applyInterface(value);
    set({ current: value });
  },
}));

/**
 * Whether the friendly interface is the one in use, for a shared component that draws itself
 * differently in each.
 */
export function useFriendly(): boolean {
  return useInterfaceStore((s) => s.current === "friendly");
}

applyInterface(useInterfaceStore.getState().current);
