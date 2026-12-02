import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { WebglAddon } from "@xterm/addon-webgl";
import { cn } from "@shellhub/design-system/cn";
import type { TerminalSession } from "@/stores/terminalStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { useAuthStore } from "@/stores/authStore";
import { useNamespace } from "@/hooks/useNamespaceRequests";
import { isLegacyNamespace } from "@/hooks/useNamespaceLegacy";
import { useRecordingsStore } from "@/stores/recordingsStore";
import { OpfsCastRecorder } from "@/utils/recordings";
import { attempt } from "@/utils/failure";
import SSHApproval from "@/pages/SSHApproval";
import { nextFontSize } from "./fontSizeShortcut";
import TerminalErrorBanner from "./TerminalErrorBanner";
import {
  openTerminalConnection,
  type Reconnecting,
  type TerminalConnection,
  type TerminalEnd,
} from "./terminalConnection";
import {
  WS_REAUTH_CANCELLED,
  endError,
  type TerminalError,
} from "./terminalErrors";

const FIT_SETTLE_MS = 100;
const HIDE_CURSOR = "\x1b[?25l";

interface TerminalInstanceProps {
  session: TerminalSession;
  visible: boolean;
}

/**
 * One live terminal: the xterm instance, its connection, and the recording. Kept mounted while
 * hidden rather than unmounted, because unmounting would drop the connection.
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
    setError(endError(end, session.deviceUid, isNewNamespace));
  });

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;
    let done = false;
    let recorderRequested = false;
    let outputBeforeRecorder: string[] | null = null;
    let sessionUid = session.sessionUid;
    const {
      theme: initTheme,
      fontFamilyWithFallback: initFont,
      fontSize: initSize,
    } = useTerminalThemeStore.getState();

    const term = new Terminal({
      theme: initTheme.colors,
      fontFamily: initFont,
      fontSize: initSize,
      cursorBlink: true,
      allowProposedApi: true,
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

    async function finalizeRecording() {
      const recorder = recorderRef.current;
      if (!recorder) return;
      recorderRef.current = null;
      const meta = await recorder.finish();
      if (meta) useRecordingsStore.getState().notify(meta);
    }

    async function startRecording() {
      if (!session.record || recorderRequested) return;
      recorderRequested = true;
      outputBeforeRecorder = [];
      try {
        const recorder = await OpfsCastRecorder.create(
          session.deviceName,
          session.deviceUid,
          session.username,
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
    const connection = openTerminalConnection(
      session,
      () => ({ cols: term.cols, rows: term.rows }),
      {
        output: (bytes) => {
          term.write(bytes);
          const text = recordingDecoder.decode(bytes, { stream: true });
          if (recorderRef.current) recorderRef.current.recordOutput(text);
          else outputBeforeRecorder?.push(text);
        },
        text: (text) => term.write(text),
        status: (status) => {
          useTerminalStore.getState().setConnectionStatus(session.id, status);
          if (status === "connected") void startRecording();
        },
        reconnecting: setReconnecting,
        session: (uid) => {
          sessionUid = uid;
          useTerminalStore.getState().setSessionUid(session.id, uid);
          recorderRef.current?.setSessionUid(uid);
        },
        approval: setApprovalCode,
        credentialsUsed: () =>
          useTerminalStore.getState().clearSensitiveData(session.id),
        end: (end) => {
          done = true;
          showEnd(end);
          void finalizeRecording();
        },
      },
    );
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
        .sessions.some((s) => s.id === session.id);
      if (stillOpen) {
        const recorder = recorderRef.current;
        recorderRef.current = null;
        void recorder?.discard();
      } else {
        void finalizeRecording();
      }
      useTerminalStore.getState().clearSensitiveData(session.id);
      observer.disconnect();
      clearTimeout(fitTimerRef.current);
      connection.close(!stillOpen);
      connectionRef.current = null;
      term.dispose();
      termRef.current = null;
      fitRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- one connection per session; re-running on every prop change would replace the terminal and drop its recording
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
