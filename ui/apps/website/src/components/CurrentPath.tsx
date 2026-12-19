import type { ReactNode } from "react";
import { CurrentPath } from "@/components/useCurrentPath";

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
