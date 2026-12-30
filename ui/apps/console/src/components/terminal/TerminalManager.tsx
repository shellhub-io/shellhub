import { cn } from "@shellhub/design-system/cn";
import { useEffect, useRef, useState } from "react";
import { useLocation } from "react-router-dom";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useWorkspaceTabs } from "@/hooks/useWorkspaceTabs";
import { useAuthStore } from "@/stores/authStore";
import {
  restoredTerminalOf,
  useTerminalStore,
  type ConnectProblem,
} from "@/stores/terminalStore";
import { saveRecording } from "@/utils/recordings";
import { buildSshid } from "@/utils/sshid";
import ConnectModal from "../ConnectModal";
import RecordingActionsMenu from "../sessions/RecordingActionsMenu";
import SessionPlayer from "../sessions/SessionPlayer";
import RecordingSnackbar from "./RecordingSnackbar";
import TerminalInstance from "./TerminalInstance";

/**
 * Holds every open terminal and session recording, stacked over the page inside the content frame.
 * It lives in the layout rather than on a page, so a session or a recording survives navigation.
 */
export default function TerminalManager() {
  const sessions = useTerminalStore((s) => s.sessions);
  const recordings = useTerminalStore((s) => s.recordings);
  const minimizeAll = useTerminalStore((s) => s.minimizeAll);
  const reconnectTarget = useTerminalStore((s) => s.reconnectTarget);
  const tenantId = useAuthStore((s) => s.tenant) ?? "";
  const { namespaces } = useNamespaces();
  const workspace = useWorkspaceTabs();
  const enteringRef = useRef<string | null>(null);

  const [connectTarget, setConnectTarget] = useState<{
    uid: string;
    name: string;
    sshid: string;
    openedOn?: string;
    login?: string;
    problem?: ConnectProblem;
  } | null>(null);

  const location = useLocation();
  if (connectTarget?.openedOn && connectTarget.openedOn !== location.pathname)
    setConnectTarget(null);

  useEffect(() => {
    if (!reconnectTarget) return;
    const home = reconnectTarget.tenant;
    if (home && home !== tenantId) {
      if (enteringRef.current === home) return;
      const homeNamespace = namespaces.find((ns) => ns.tenant_id === home);
      if (!homeNamespace) {
        useTerminalStore.getState().clearReconnect();
        return;
      }
      enteringRef.current = home;
      void workspace.openNamespace(home, homeNamespace.name).then((entered) => {
        enteringRef.current = null;
        if (!entered) useTerminalStore.getState().clearReconnect();
      });
      return;
    }
    useTerminalStore.getState().clearReconnect();
    const nsName = namespaces.find((ns) => ns.tenant_id === tenantId)?.name;
    const sshid = nsName
      ? buildSshid(nsName, reconnectTarget.deviceName)
      : reconnectTarget.deviceUid;
    // eslint-disable-next-line react-hooks/set-state-in-effect -- the reconnect request comes from the terminal store, outside React, and opens the dialog only after the namespace is entered
    setConnectTarget({
      uid: reconnectTarget.deviceUid,
      name: reconnectTarget.deviceName,
      sshid,
      openedOn: reconnectTarget.tenant ? undefined : location.pathname,
      login: reconnectTarget.login,
      problem: reconnectTarget.problem,
    });
  }, [reconnectTarget, tenantId, namespaces, workspace, location.pathname]);

  const prevPathRef = useRef(location.pathname);
  useEffect(() => {
    const leftPage = location.pathname !== prevPathRef.current;
    prevPathRef.current = location.pathname;
    const restoring = restoredTerminalOf(location.state);
    if (restoring && useTerminalStore.getState().showPendingRestore(restoring))
      return;
    if (leftPage) minimizeAll();
  }, [location.pathname, location.state, minimizeAll]);

  return (
    <>
      {connectTarget && (
        <ConnectModal
          open
          login={connectTarget.login}
          problem={connectTarget.problem}
          onClose={() => setConnectTarget(null)}
          deviceUid={connectTarget.uid}
          deviceName={connectTarget.name}
          sshid={connectTarget.sshid}
        />
      )}

      {sessions.map((s) => {
        const isVisible = s.state !== "minimized";

        return (
          <section
            key={s.id}
            aria-label={`Terminal for ${s.deviceName}`}
            aria-hidden={!isVisible}
            inert={!isVisible}
            className={cn(
              "absolute inset-0 z-terminal flex flex-col bg-background",
              "transition-[opacity,transform] duration-200 ease-out",
              isVisible
                ? "opacity-100 translate-y-0"
                : "opacity-0 translate-y-3 pointer-events-none",
            )}
          >
            <TerminalInstance session={s} visible={isVisible} />
          </section>
        );
      })}

      {recordings.map((r) => (
        <section
          key={r.id}
          aria-label={`Recording of ${r.title}`}
          hidden={!r.shown}
          className="absolute inset-0 z-terminal"
        >
          <SessionPlayer
            logs={r.logs}
            visible={r.shown}
            actions={
              <RecordingActionsMenu
                sessionUid={r.sessionUid}
                recorded={r.recorded}
                seats={[r.seat]}
                placement="top-end"
                portal={false}
                loaded
                onDownload={() => saveRecording(r.logs, r.filename)}
              />
            }
          />
        </section>
      ))}

      <RecordingSnackbar />
    </>
  );
}
