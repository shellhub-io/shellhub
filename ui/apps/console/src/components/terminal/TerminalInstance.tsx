import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { WebglAddon } from "@xterm/addon-webgl";
import { Buffer } from "buffer";
import {
  createWebSshSession,
  resumeWebSshSession,
  type CreateWebSshSessionData,
} from "@/client";
import { generateSignature } from "@/utils/sshKeys";
import type { TerminalSession } from "@/stores/terminalStore";
import { useTerminalStore } from "@/stores/terminalStore";
import { useTerminalThemeStore } from "@/stores/terminalThemeStore";
import { useAuthStore } from "@/stores/authStore";
import { useNamespace } from "@/hooks/useNamespaceRequests";
import { isLegacyNamespace } from "@/hooks/useNamespaceLegacy";
import { useRecordingsStore } from "@/stores/recordingsStore";
import { OpfsCastRecorder } from "@/utils/recordings";
import { isSdkError } from "@/api/errors";
import { nextFontSize } from "./fontSizeShortcut";
import type { TerminalError } from "./terminalErrors";
import TerminalErrorBanner from "./TerminalErrorBanner";
import {
  WS_KIND,
  ACCESS_DENIED_ERROR,
  HTTP_CONNECT_ERROR,
  WS_CLOSE_ERROR,
  WS_NETWORK_ERROR,
  RECONNECT_FAILED_ERROR,
  CREDENTIALS_NOT_FOUND,
  WS_REAUTH_CANCELLED,
  parseMessage,
  resolveError,
} from "./terminalErrors";
import SSHApproval from "@/pages/SSHApproval";
import { cn } from "@shellhub/design-system/cn";
import { attempt } from "@/utils/failure";

const FIT_SETTLE_MS = 100;
const RESUME_DEADLINE_MS = 6 * 60_000;
const MAX_RECONNECT_DELAY_MS = 30_000;

function nextReconnectDelay(delay: number) {
  return Math.min(Math.max(delay * 2, 1000), MAX_RECONNECT_DELAY_MS);
}

interface TerminalInstanceProps {
  session: TerminalSession;
  visible: boolean;
}

/**
 * One live terminal: the xterm instance, its WebSocket, and the recording. Kept mounted while
 * hidden rather than unmounted, because unmounting would drop the connection.
 */
export default function TerminalInstance({
  session,
  visible,
}: TerminalInstanceProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const termRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const wsRef = useRef<WebSocket | null>(null);

  const answerApproval = (confirmationCode: string) => {
    const ws = wsRef.current;
    if (ws?.readyState !== WebSocket.OPEN) return;

    ws.send(
      JSON.stringify({ kind: WS_KIND.REAUTH_DONE, data: confirmationCode }),
    );
  };
  const observerRef = useRef<ResizeObserver | null>(null);
  const prevVisibleRef = useRef(visible);
  const visibleRef = useRef(visible);
  const fitTimerRef = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );
  const resizeRegisteredRef = useRef(false);
  const recorderRef = useRef<OpfsCastRecorder | null>(null);
  const [error, setError] = useState<TerminalError | null>(null);
  const [approvalCode, setApprovalCode] = useState<string | null>(null);
  const [reconnecting, setReconnecting] = useState<
    null | "retrying" | "otherNamespace"
  >(null);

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

  const updateStatus = (s: "connecting" | "connected" | "disconnected") => {
    useTerminalStore.getState().setConnectionStatus(session.id, s);
  };

  useEffect(() => {
    let cancelled = false;
    let ended = false;
    let lastError = false;
    let sessionUid: string | undefined;
    let receivedBytes = 0;
    let recorderRequested = false;
    const {
      theme: initTheme,
      fontFamilyWithFallback: initFont,
      fontSize: initSize,
    } = useTerminalThemeStore.getState();

    async function finalizeRecording() {
      const recorder = recorderRef.current;
      if (!recorder) return;
      recorderRef.current = null;
      const meta = await recorder.finish();
      if (meta) useRecordingsStore.getState().notify(meta);
    }

    function endTerminal(reason: TerminalError | null) {
      ended = true;
      setReconnecting(null);
      updateStatus("disconnected");
      if (reason) setError(reason);
      void finalizeRecording();
    }

    async function connect() {
      updateStatus("connecting");

      const shared = {
        device: session.deviceUid,
        username: session.username,
        resumable: true,
      };
      const body: CreateWebSshSessionData["body"] = session.fingerprint
        ? {
            ...shared,
            fingerprint: session.fingerprint,
            public_key: session.publicKeyLine,
          }
        : { ...shared, password: session.password ?? "" };

      let token: string;
      try {
        const { data } = await createWebSshSession({
          body,
          throwOnError: true,
        });
        token = data.token;
      } catch (err) {
        if (cancelled) return;
        endTerminal(
          isSdkError(err) && err.status === 403
            ? ACCESS_DENIED_ERROR
            : HTTP_CONNECT_ERROR,
        );
        return;
      }

      if (cancelled) return;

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

      if (!containerRef.current) return;
      term.open(containerRef.current);

      attempt(() => term.loadAddon(new WebglAddon()));

      fitAddon.fit();
      const { cols, rows } = term;

      resizeRegisteredRef.current = false;
      let reconnectDelay = 0;
      let giveUpAt = 0;

      const recordingDecoder = new TextDecoder("utf-8");

      let keyMaterial: string | undefined = session.privateKey;
      let keyPassphrase: string | undefined = session.passphrase;
      const browserKey = session.browserKey;

      const sendWhenOpen = (message: object) => {
        const ws = wsRef.current;
        if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify(message));
      };

      const registerResizeHandler = () => {
        if (resizeRegisteredRef.current) return;
        resizeRegisteredRef.current = true;

        term.onResize(({ cols, rows }) => {
          sendWhenOpen({ kind: WS_KIND.RESIZE, data: { cols, rows } });
          recorderRef.current?.recordResize(cols, rows);
        });
      };

      async function startRecording() {
        if (!session.record || recorderRequested) return;
        recorderRequested = true;
        try {
          const recorder = await OpfsCastRecorder.create(
            session.deviceName,
            session.deviceUid,
            session.username,
          );
          if (cancelled || ended) {
            await recorder.discard();
            return;
          }
          recorderRef.current = recorder;
          if (sessionUid) {
            recorder.setSessionUid(sessionUid);
          }
          recorder.start(cols, rows);
        } catch (err) {
          console.error("session recording: could not start", err);
        }
      }

      async function reconnect(uid: string) {
        setReconnecting((shown) => shown ?? "retrying");
        updateStatus("connecting");
        giveUpAt ||= Date.now() + RESUME_DEADLINE_MS;
        for (;;) {
          await new Promise((resolve) => setTimeout(resolve, reconnectDelay));
          reconnectDelay = nextReconnectDelay(reconnectDelay);
          if (cancelled) return;
          if (Date.now() >= giveUpAt) {
            endTerminal(RECONNECT_FAILED_ERROR);
            return;
          }
          try {
            const { data } = await resumeWebSshSession({
              body: { session: uid },
              throwOnError: true,
            });
            if (cancelled) return;
            openSocket(data.token, true);
            return;
          } catch (err) {
            if (cancelled) return;
            const status = isSdkError(err) ? err.status : undefined;
            if (status === 404 || status === 401) {
              endTerminal(WS_CLOSE_ERROR);
              return;
            }
            setReconnecting(status === 403 ? "otherNamespace" : "retrying");
          }
        }
      }

      function openSocket(token: string, resuming: boolean) {
        const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
        const ws = new WebSocket(
          `${proto}//${window.location.host}/ws/ssh?token=${token}&offset=${receivedBytes}&cols=${term.cols}&rows=${term.rows}`,
        );
        ws.binaryType = "arraybuffer";
        wsRef.current = ws;
        let socketFailed = false;

        const markConnected = () => {
          reconnectDelay = 0;
          giveUpAt = 0;
          setReconnecting(null);
          updateStatus("connected");
        };

        ws.onopen = async () => {
          if (cancelled || resuming) return;
          markConnected();
          await startRecording();
        };

        ws.onmessage = (event) => {
          if (cancelled) return;
          if (typeof event.data !== "string") {
            const bytes = new Uint8Array(event.data as ArrayBuffer);
            receivedBytes += bytes.byteLength;
            term.write(bytes);
            const decoded = recordingDecoder.decode(bytes, { stream: true });
            recorderRef.current?.recordOutput(decoded);
            registerResizeHandler();
            return;
          }

          void (async () => {
            const textData = String(event.data as unknown);
            const msg = parseMessage(textData);
            if (!msg) {
              if (!lastError) term.write(textData);
              return;
            }

            switch (msg.kind) {
              case WS_KIND.SIGNATURE: {
                if (!browserKey && !keyMaterial) return;
                const challengeBuffer = Buffer.from(msg.data, "base64");
                try {
                  let signature: string;
                  if (browserKey) {
                    const sig = await crypto.subtle.sign(
                      { name: "Ed25519" },
                      browserKey,
                      challengeBuffer,
                    );
                    signature = Buffer.from(sig).toString("base64");
                  } else {
                    signature = generateSignature(
                      keyMaterial as string,
                      challengeBuffer,
                      keyPassphrase,
                    );
                  }
                  ws.send(
                    JSON.stringify({ kind: WS_KIND.SIGNATURE, data: signature }),
                  );
                } catch {
                  term.write(
                    "\r\n\x1b[1;31mFailed to sign authentication challenge.\x1b[0m\r\n",
                  );
                  keyMaterial = undefined;
                  keyPassphrase = undefined;
                  useTerminalStore.getState().clearSensitiveData(session.id);
                  ws.close();
                  return;
                }
                keyMaterial = undefined;
                keyPassphrase = undefined;
                useTerminalStore.getState().clearSensitiveData(session.id);
                registerResizeHandler();
                break;
              }
              case WS_KIND.ERROR: {
                if (resuming && msg.data === CREDENTIALS_NOT_FOUND) break;
                lastError = true;
                endTerminal(
                  resolveError(msg.data, session.deviceUid, isNewNamespace),
                );
                break;
              }
              case WS_KIND.OFFSET: {
                receivedBytes = Number(msg.data);
                markConnected();
                break;
              }
              case WS_KIND.SESSION: {
                sessionUid = msg.data;
                recorderRef.current?.setSessionUid(msg.data);
                break;
              }
              case WS_KIND.REAUTH: {
                setApprovalCode(msg.data);
                break;
              }
              default:
                break;
            }
          })();
        };

        ws.onclose = () => {
          if (cancelled) return;
          if (lastError) endTerminal(null);
          else if (sessionUid) void reconnect(sessionUid);
          else endTerminal(socketFailed ? WS_NETWORK_ERROR : WS_CLOSE_ERROR);
        };

        ws.onerror = () => {
          socketFailed = true;
        };
      }

      openSocket(token, false);

      term.onData((data) => {
        sendWhenOpen({ kind: WS_KIND.INPUT, data: data.slice(0, 4096) });
      });

      const observer = new ResizeObserver(fitWhenSettled);
      observer.observe(containerRef.current);
      observerRef.current = observer;

      term.focus();
    }

    void connect();

    return () => {
      cancelled = true;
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
      observerRef.current?.disconnect();
      observerRef.current = null;
      clearTimeout(fitTimerRef.current);
      if (wsRef.current) {
        wsRef.current.onopen = null;
        wsRef.current.onclose = null;
        wsRef.current.onerror = null;
        wsRef.current.onmessage = null;
        if (!stillOpen && wsRef.current.readyState === WebSocket.OPEN) {
          wsRef.current.send(JSON.stringify({ kind: WS_KIND.CLOSE }));
        }
        wsRef.current.close();
        wsRef.current = null;
      }
      termRef.current?.dispose();
      termRef.current = null;
      fitRef.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session.id]);

  useEffect(() => {
    const term = termRef.current;
    if (!term) return;
    term.options.theme = theme.colors;
  }, [theme]);

  useEffect(() => {
    const term = termRef.current;
    if (!term) return;
    term.options.fontFamily = fontFamilyWithFallback;
    if (visibleRef.current) fitRef.current?.fit();
  }, [fontFamilyWithFallback]);

  useEffect(() => {
    const term = termRef.current;
    if (!term) return;
    term.options.fontSize = fontSize;
    if (visibleRef.current) fitRef.current?.fit();
  }, [fontSize]);

  useEffect(() => {
    const term = termRef.current;
    if (!term || error === null) return;
    term.options.cursorBlink = false;
    term.blur();
    term.write("\x1b[?25l"); // CSI sequence to hide cursor
  }, [error]);

  useEffect(() => {
    visibleRef.current = visible;
    if (!prevVisibleRef.current && visible && error === null) {
      fitWhenSettled();
      requestAnimationFrame(() => termRef.current?.focus());
    }
    prevVisibleRef.current = visible;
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
            answerApproval("");
            setApprovalCode(null);
            setError(WS_REAUTH_CANCELLED);
          }}
          onDecided={(confirmationCode) => {
            answerApproval(confirmationCode);
            setApprovalCode(null);
            requestAnimationFrame(() => termRef.current?.focus());
          }}
        />
      )}
    </div>
  );
}
