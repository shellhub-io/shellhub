import { useQuery } from "@tanstack/react-query";
import { listWebSshSessionsOptions } from "@/client";
import type { KeptTerminal } from "@/hooks/useResumeTerminal";
import { useActiveTerminalsStore } from "@/stores/activeTerminalsStore";
import { useAuthStore } from "@/stores/authStore";
import {
  useOrderedWindows,
  useTerminalStore,
  type TerminalSession,
} from "@/stores/terminalStore";
import { keptWindow, windowLabel } from "./words";

const REFRESH_MS = 30_000;

interface ActiveTerminals {
  open: { session: TerminalSession; label: string }[];
  kept: { terminal: KeptTerminal; label: string }[];
  more: number;
}

/**
 * The user's terminals, up to the number this browser is set to list. open are those with a window
 * in this tab and come first; the one on screen and any not connected are listed even past the
 * limit, since the full list may not offer them. kept fills what is left with the newest the server
 * keeps for the active namespace: left behind by a tab that closed, or open in another browser. more
 * counts the rest, those of other namespaces included. One closed in this tab is left out at once,
 * without waiting for the server's list to catch up.
 */
export function useActiveTerminals(): ActiveTerminals {
  const limit = useActiveTerminalsStore((s) => s.limit);
  const tenant = useAuthStore((s) => s.tenant);
  const ids = useOrderedWindows();
  const sessions = useTerminalStore((s) => s.sessions);
  const closed = useTerminalStore((s) => s.closedUids);
  const { data = [] } = useQuery({
    ...listWebSshSessionsOptions(),
    refetchInterval: REFRESH_MS,
  });

  const windows = ids
    .map((id) => sessions.find((session) => session.id === id))
    .filter((session) => session !== undefined);
  const open = windows.filter(
    (session, index) =>
      index < limit ||
      session.state === "shown" ||
      session.connectionStatus !== "connected",
  );

  const gone = new Set([...closed, ...sessions.map((s) => s.sessionUid)]);
  const left = data
    .filter((terminal) => !gone.has(terminal.session))
    .sort((a, b) => b.opened_at.localeCompare(a.opened_at));
  const kept = left
    .filter((terminal) => terminal.tenant_id === tenant)
    .slice(0, Math.max(0, limit - open.length));

  const listed = [...open, ...kept.map(keptWindow)];

  return {
    open: open.map((session) => ({
      session,
      label: windowLabel(session, listed),
    })),
    kept: kept.map((terminal) => ({
      terminal,
      label: windowLabel(keptWindow(terminal), listed),
    })),
    more: windows.length - open.length + left.length - kept.length,
  };
}
