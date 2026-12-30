import { useEffect, useState } from "react";
import { useLeftTerminalTipStore } from "@/stores/leftTerminalTipStore";
import {
  useTerminalStore,
  useWindowShown,
  type TerminalSession,
} from "@/stores/terminalStore";

const onScreen = (sessions: TerminalSession[]) =>
  sessions.find((session) => session.state === "shown");

/**
 * The connected terminal the user just left for a page, until it is closed, another window covers
 * the page, or they learned it stays open. Going back to it counts as having learned. Moving from
 * one terminal to another is not leaving.
 */
export function useLeftTerminal(): TerminalSession | undefined {
  const learned = useLeftTerminalTipStore((s) => s.learned);
  const covered = useWindowShown();
  const [leftId, setLeftId] = useState<string | null>(null);
  const left = useTerminalStore((s) =>
    s.sessions.find((session) => session.id === leftId),
  );

  useEffect(() => {
    let last: string | null = null;
    return useTerminalStore.subscribe((now, before) => {
      const was = onScreen(before.sessions);
      const is = onScreen(now.sessions);
      if (is && !was && is.id === last)
        useLeftTerminalTipStore.getState().learn();
      if (!was || is || was.connectionStatus !== "connected") return;
      last = was.id;
      setLeftId(was.id);
    });
  }, []);

  return learned || covered ? undefined : left;
}
