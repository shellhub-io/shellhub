import { useSyncExternalStore } from "react";

const noSubscription = () => () => {};

/**
 * Whether the page has hydrated: false while rendering on the server and during hydration, true
 * once the component renders in the browser.
 */
export function useHydrated(): boolean {
  return useSyncExternalStore(
    noSubscription,
    () => true,
    () => false,
  );
}

/**
 * useLocationSearch returns the query string of the page's URL, read on each render. It is empty
 * while rendering on the server and during hydration, so the prerendered page carries no
 * query-dependent markup. It does not subscribe, so a history change alone does not re-render it.
 */
export function useLocationSearch(): string {
  return useSyncExternalStore(
    noSubscription,
    () => window.location.search,
    () => "",
  );
}
