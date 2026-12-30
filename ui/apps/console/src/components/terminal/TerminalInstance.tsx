import { cn } from "@shellhub/design-system/cn";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { WebglAddon } from "@xterm/addon-webgl";
import { Terminal } from "@xterm/xterm";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import RegisterBrowser from "@/components/containers/RegisterBrowser";
import { isLegacyNamespace } from "@/hooks/useNamespaceLegacy";
import { useNamespace } from "@/hooks/useNamespaceRequests";
import SSHApproval from "@/pages/SSHApproval";
import { useAuthStore } from "@/stores/authStore";
import { useRecordingsStore } from "@/stores/recordingsStore";
import type { TerminalSession } from "@/stores/terminalStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { attempt } from "@/utils/failure";
import { OpfsCastRecorder } from "@/utils/recordings";
import { nextFontSize } from "./fontSizeShortcut";
import { openLogConnection } from "./logConnection";
import {
  openTerminalConnection,
  type Reconnecting,
  type TerminalConnection,
  type TerminalConnectionEvents,
  type TerminalEnd,
} from "./terminalConnection";
import TerminalErrorBanner from "./TerminalErrorBanner";
import {
  WS_REAUTH_CANCELLED,
  endError,
  type TerminalError,
} from "./terminalErrors";

const FIT_SETTLE_MS = 100;
const HIDE_CURSOR = "\x1b[?25l";
const LOG_SCROLLBACK = 10_000;

interface TerminalInstanceProps {
  session: TerminalSession;
  visible: boolean;
}

/**
 * One live terminal: the xterm instance, its connection, and the recording. Kept mounted while
 * hidden rather than unmounted, because unmounting would drop the connection. A terminal in a container
 * asks to register the browser when the server wants it, and opens again once it is.
 */
export default function TerminalInstance({
  session,
  visible,
}: TerminalInstanceProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const connectionRef = useRef<TerminalConnection | null>(null);
  const visibleRef = useRef(visible);
  const fitTimerRef = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );
  const recorderRef = useRef<OpfsCastRecorder | null>(null);
  const [error, setError] = useState<TerminalError | null>(null);
  const [approvalCode, setApprovalCode] = useState<string | null>(null);
  const [registering, setRegistering] = useState(false);
  const [reconnecting, setReconnecting] = useState<Reconnecting>(null);

  const { theme, fontFamilyWithFallback, fontSize } = useTerminalThemeStore();

  const fitWhenSettled = useEffectEvent(() => {
    clearTimeout(fitTimerRef.current);
    fitTimerRef.current = setTimeout(() => {
      if (visibleRef.current) fitRef.current?.fit();
    }, FIT_SETTLE_MS);
  });

  const activeTenant = useAuthStore((s) => s.tenant);
  const { namespace } = useNamespace(session.tenant ?? activeTenant ?? "");
  const isNewNamespace = !isLegacyNamespace(namespace);

  const showEnd = useEffectEvent((end: TerminalEnd) => {
    setRegistering(end.reason === "unregistered");
    setError(endError(end, session.deviceUid, isNewNamespace));
  });

  const sessionAtOpen = useEffectEvent(() => session);

  useEffect(() => {
    const opened = sessionAtOpen();
    const container = containerRef.current;
    if (!container) return;
    let done = false;
    let recorderRequested = false;
    let outputBeforeRecorder: string[] | null = null;
    let sessionUid = opened.sessionUid;
    const {
      theme: initTheme,
      fontFamilyWithFallback: initFont,
      fontSize: initSize,
    } = useTerminalThemeStore.getState();

    const term = new Terminal({
      theme: initTheme.colors,
      fontFamily: initFont,
      fontSize: initSize,
      cursorBlink: !opened.container?.logs,
      allowProposedApi: true,
      ...(opened.container?.logs && {
        convertEol: true,
        disableStdin: true,
        scrollback: LOG_SCROLLBACK,
      }),
    });
    termRef.current = term;

    term.attachCustomKeyEventHandler((event) => {
      if (event.type !== "keydown") return true;

      const { fontSize, setFontSize } = useTerminalThemeStore.getState();
      const next = nextFontSize(fontSize, event);
      if (next === null) return true;

      setFontSize(next);

      event.preventDefault();

      return false;
    });

    const fitAddon = new FitAddon();
    fitRef.current = fitAddon;
    term.loadAddon(fitAddon);
    term.loadAddon(new WebLinksAddon());
    term.open(container);
    attempt(() => term.loadAddon(new WebglAddon()));
    fitAddon.fit();
    if (opened.container?.logs) term.write(HIDE_CURSOR);

    async function finalizeRecording() {
      const recorder = recorderRef.current;
      if (!recorder) return;
      recorderRef.current = null;
      const meta = await recorder.finish();
      if (meta) useRecordingsStore.getState().notify(meta);
    }

    async function startRecording() {
      if (!opened.record || recorderRequested) return;
      recorderRequested = true;
      outputBeforeRecorder = [];
      try {
        const recorder = await OpfsCastRecorder.create(
          opened.deviceName,
          opened.deviceUid,
          opened.username,
        );
        if (done) {
          await recorder.discard();
          return;
        }
        recorderRef.current = recorder;
        if (sessionUid) recorder.setSessionUid(sessionUid);
        recorder.start(term.cols, term.rows);
        outputBeforeRecorder?.forEach((text) => recorder.recordOutput(text));
      } catch (err) {
        console.error("session recording: could not start", err);
      } finally {
        outputBeforeRecorder = null;
      }
    }

    const recordingDecoder = new TextDecoder("utf-8");
    const size = () => ({ cols: term.cols, rows: term.rows });
    const events: TerminalConnectionEvents = {
      output: (bytes) => {
        term.write(bytes);
        const text = recordingDecoder.decode(bytes, { stream: true });
        if (recorderRef.current) recorderRef.current.recordOutput(text);
        else outputBeforeRecorder?.push(text);
      },
      text: (text) => term.write(text),
      status: (status) => {
        useTerminalStore.getState().setConnectionStatus(opened.id, status);
        if (status === "connected") void startRecording();
      },
      reconnecting: setReconnecting,
      session: (uid) => {
        sessionUid = uid;
        useTerminalStore.getState().setSessionUid(opened.id, uid);
        recorderRef.current?.setSessionUid(uid);
      },
      approval: setApprovalCode,
      credentialsUsed: () =>
        useTerminalStore.getState().clearSensitiveData(opened.id),
      end: (end) => {
        done = true;
        showEnd(end);
        void finalizeRecording();
      },
    };
    const connection = opened.container?.logs
      ? openLogConnection(
          {
            deviceUid: opened.deviceUid,
            containerId: opened.container.id,
            tenant: opened.tenant,
          },
          {
            ...events,
            output: (bytes) =>
              new Promise((parsed) => term.write(bytes, parsed)),
          },
        )
      : openTerminalConnection(opened, size, events);
    connectionRef.current = connection;

    term.onData((data) => connection.input(data));
    term.onResize(({ cols, rows }) => {
      connection.resize(cols, rows);
      recorderRef.current?.recordResize(cols, rows);
    });

    const observer = new ResizeObserver(fitWhenSettled);
    observer.observe(container);

    term.focus();

    return () => {
      done = true;
      const stillOpen = useTerminalStore
        .getState()
        .sessions.some((s) => s.id === opened.id);
      if (stillOpen) {
        const recorder = recorderRef.current;
        recorderRef.current = null;
        void recorder?.discard();
      } else {
        void finalizeRecording();
      }
      useTerminalStore.getState().clearSensitiveData(opened.id);
      observer.disconnect();
      clearTimeout(fitTimerRef.current);
      connection.close(!stillOpen);
      connectionRef.current = null;
      term.dispose();
      termRef.current = null;
      fitRef.current = null;
    };
  }, [session.id]);

  useEffect(() => {
    const term = termRef.current;
    if (!term) return;
    term.options.theme = theme.colors;
    term.options.fontFamily = fontFamilyWithFallback;
    term.options.fontSize = fontSize;
    if (visibleRef.current) fitRef.current?.fit();
  }, [theme, fontFamilyWithFallback, fontSize]);

  useEffect(() => {
    const term = termRef.current;
    if (!term || error === null) return;
    term.options.cursorBlink = false;
    term.blur();
    term.write(HIDE_CURSOR);
  }, [error]);

  useEffect(() => {
    const wasVisible = visibleRef.current;
    visibleRef.current = visible;
    if (!wasVisible && visible && error === null) {
      fitWhenSettled();
      requestAnimationFrame(() => termRef.current?.focus());
    }
  }, [visible, error]);

  return (
    <div className="relative flex-1 flex flex-col overflow-hidden">
      {error !== null && (
        <TerminalErrorBanner error={error} sessionId={session.id} />
      )}
      {reconnecting && (
        <div
          // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
          role="status"
          className="absolute top-2 left-1/2 -translate-x-1/2 z-10 px-2 py-0.5 rounded-md bg-black/40 backdrop-blur-sm pointer-events-none select-none text-2xs font-semibold tracking-wide text-accent-yellow"
        >
          Reconnecting…
          {reconnecting === "otherNamespace" &&
            " Switch back to this device's namespace to resume."}
        </div>
      )}
      {session.record && session.connectionStatus === "connected" && (
        <div className="absolute top-2 right-3 z-10 flex items-center gap-1.5 px-2 py-0.5 rounded-md bg-black/40 backdrop-blur-sm pointer-events-none select-none">
          <span className="w-1.5 h-1.5 rounded-full bg-accent-red animate-pulse shadow-[0_0_4px_rgba(220,80,80,0.7)]" />
          <span className="text-2xs font-semibold tracking-wide text-accent-red">
            REC
          </span>
        </div>
      )}
      <div
        style={{ backgroundColor: theme.colors.background }}
        className={cn(
          "flex-1 min-h-0 flex px-3 py-2",
          error !== null && "opacity-30 pointer-events-none",
        )}
      >
        <div ref={containerRef} className="flex-1 min-w-0 min-h-0" />
      </div>
      {registering && (
        <RegisterBrowser
          onClose={(registered) => {
            const { close, closeAndReconnect } = useTerminalStore.getState();
            if (registered) closeAndReconnect(session.id);
            else close(session.id);
          }}
        />
      )}
      {approvalCode && (
        <SSHApproval
          flow="confirm"
          code={approvalCode}
          onClose={() => {
            connectionRef.current?.answerApproval("");
            setApprovalCode(null);
            setError(WS_REAUTH_CANCELLED);
          }}
          onDecided={(confirmationCode) => {
            connectionRef.current?.answerApproval(confirmationCode);
            setApprovalCode(null);
            requestAnimationFrame(() => termRef.current?.focus());
          }}
        />
      )}
    </div>
  );
}
