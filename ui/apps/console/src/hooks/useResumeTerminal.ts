import { useState } from "react";
import type { ListWebSshSessionsResponse } from "@/client";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useAuthStore } from "@/stores/authStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { generateRandomUUID } from "@/utils/random-uuid";

/**
 * A terminal the server keeps running for the signed-in account, whether a browser is attached to it
 * or not.
 */
export type KeptTerminal = ListWebSshSessionsResponse[number];

/**
 * Brings a terminal the server keeps back into this tab. resume enters the terminal's namespace first
 * when it is not the active one, brings a window already open here forward instead of attaching
 * twice, and replaces one whose connection here ended. It resolves false, with unreachable set to
 * the namespace's name, when that namespace could not be entered. resuming is the session being
 * brought back. It does not ask before taking a terminal from another browser; the caller does.
 */
export function useResumeTerminal() {
  const activeTenant = useAuthStore((s) => s.tenant);
  const openHere = useTerminalStore((s) => s.sessions);
  const { namespaces } = useNamespaces();
  const workspace = useWorkspaceTabs();
  const [unreachable, setUnreachable] = useState<string | null>(null);
  const [resuming, setResuming] = useState<string | null>(null);

  const namespaceName = (tenant: string) =>
    namespaces.find((ns) => ns.tenant_id === tenant)?.name ?? tenant;
  const inThisTab = (terminal: KeptTerminal) =>
    openHere.find(
      (s) =>
        s.sessionUid === terminal.session &&
        s.connectionStatus !== "disconnected",
    );

  const resume = async (terminal: KeptTerminal): Promise<boolean> => {
    setUnreachable(null);
    const local = inThisTab(terminal);
    if (local) {
      void workspace.showTerminal(local);
      return true;
    }
    const ended = openHere.find((s) => s.sessionUid === terminal.session);
    if (ended) useTerminalStore.getState().close(ended.id);
    const id = generateRandomUUID();
    if (terminal.tenant_id !== activeTenant) {
      const name = namespaceName(terminal.tenant_id);
      setResuming(terminal.session);
      const entered = await workspace
        .openNamespace(terminal.tenant_id, name, { restoreSession: id })
        .finally(() => setResuming(null));
      if (!entered) {
        setUnreachable(name);
        return false;
      }
    }
    useTerminalStore.getState().open(
      {
        deviceUid: terminal.device,
        deviceName: terminal.device_name,
        username: terminal.username,
        password: "",
        tenant: terminal.tenant_id,
        sessionUid: terminal.session,
      },
      id,
    );
    return true;
  };

  return { namespaceName, inThisTab, resume, resuming, unreachable };
}
