import { createContext, useContext } from "react";

/**
 * CurrentPath holds the path of the page being rendered. CurrentPathProvider sets it.
 */
export const CurrentPath = createContext("/");

/**
 * Returns the path of the page being rendered, "/" when no provider is above.
 */
export function useCurrentPath(): string {
  return useContext(CurrentPath);
}
