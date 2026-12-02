import { createContext, useContext, type ReactNode } from "react";

const CurrentPath = createContext("/");

/**
 * Provides the path of the page being rendered. Every page is built ahead of time, one HTML file
 * per path, so the path is known when the page renders and the navigation marks its own entry
 * without reading the browser's location.
 */
export function CurrentPathProvider({
  value,
  children,
}: {
  value: string;
  children: ReactNode;
}) {
  return <CurrentPath.Provider value={value}>{children}</CurrentPath.Provider>;
}

/**
 * Returns the path of the page being rendered, "/" when no provider is above.
 */
// eslint-disable-next-line react-refresh/only-export-components -- the hook reads the context this file owns, so it lives beside its provider
export function useCurrentPath(): string {
  return useContext(CurrentPath);
}
