import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { useShallow } from "zustand/react/shallow";
import { moveById } from "@/utils/moveById";
import { generateRandomUUID } from "@/utils/random-uuid";
import { storedUserId } from "./authSession";
import { useAuthStore } from "./authStore";
import { useRecentDevicesStore } from "./recentDevicesStore";

/**
 * How a terminal window is displayed. A shown terminal fills the window. A minimized one keeps
 * its session alive, since the connection is not torn down until the session is closed.
 */
export type TerminalWindowState = "shown" | "minimized";
/**
 * Where a terminal's connection stands.
 */
export type ConnectionStatus = "connecting" | "connected" | "disconnected";

/**
 * One open terminal. The credentials are in memory only. The private key, its passphrase and the
 * password are cleared once the server's key challenge has been answered or failed, or when the
 * terminal's TerminalInstance unmounts; browserKey stays until the terminal closes. sessionUid is
 * the server's session, set once it starts. A terminal brought back by a reload of the tab has
 * its sessionUid and no credentials, and resumes that session. container is set on a terminal in a
 * container of the device, which has no username or credentials. One that follows a log has no
 * sessionUid either, and a reload follows it again.
 */
export interface TerminalSession {
  id: string;
  deviceUid: string;
  deviceName: string;
  username: string;
  password: string;
  fingerprint?: string;
  privateKey?: string;
  passphrase?: string;
  browserKey?: CryptoKey;
  publicKeyLine?: string;
  state: TerminalWindowState;
  connectionStatus: ConnectionStatus;
  record?: boolean;
  tenant?: string;
  sessionUid?: string;
  owner?: string | null;
  container?: OpenContainer;
}

/**
 * The container a terminal is in. With logs, the terminal follows what the container writes and takes no
 * input.
 */
export type OpenContainer = { id: string; name: string; logs?: boolean };

/**
 * What to call a terminal: the container it is in, or its device.
 */
export function terminalName({
  container,
  deviceName,
}: Pick<TerminalSession, "container" | "deviceName">): string {
  return container?.name ?? deviceName;
}

/**
 * How a terminal is listed: its name, or whose log it follows.
 */
export function terminalLabel(
  session: Pick<TerminalSession, "container" | "deviceName">,
): string {
  const name = terminalName(session);
  return session.container?.logs ? `Log of ${name}` : name;
}

/**
 * The open terminal on the device itself, leaving out those in its containers.
 */
export function deviceTerminal(
  sessions: TerminalSession[],
  deviceUid: string,
): TerminalSession | undefined {
  return sessions.find((s) => s.deviceUid === deviceUid && !s.container);
}

/**
 * The device a closed terminal offers to reconnect to, which is all that outlives the session.
 * tenant is the namespace the device belongs to, when that may not be the active one.
 */
export interface ReconnectTarget {
  deviceUid: string;
  deviceName: string;
  tenant?: string;
}

/**
 * An open recording of one seat of a session, played in its own tab beside the terminals. The
 * recording is held whole, since it was fetched once to open the tab; id is recordingId of the
 * session's uid and the seat, so playing the same seat again brings its tab forward instead of
 * opening another. filename is what a download of it is saved as, and recorded says whether the
 * server holds a copy too.
 */
export interface RecordingView {
  id: string;
  sessionUid: string;
  seat: number;
  title: string;
  tenant?: string;
  logs: string;
  filename: string;
  recorded: boolean;
  shown: boolean;
}

interface TerminalState {
  sessions: TerminalSession[];
  recordings: RecordingView[];
  windowOrder: string[];
  reconnectTarget: ReconnectTarget | null;
  restoreAfterNavigation: string | null;
  setRestoreAfterNavigation: (id: string | null) => void;
  showPendingRestore: (id: string) => boolean;
  open: (
    params: Omit<
      TerminalSession,
      "id" | "state" | "connectionStatus" | "owner"
    >,
    id?: string,
  ) => void;
  enterContainer: (
    device: { uid: string; name: string },
    container: OpenContainer,
  ) => void;
  minimizeAll: () => void;
  restore: (id: string) => void;
  close: (id: string) => void;
  closeAndReconnect: (id: string) => void;
  requestConnect: (deviceUid: string, deviceName: string) => void;
  connect: (deviceUid: string, deviceName: string) => void;
  clearReconnect: () => void;
  setConnectionStatus: (id: string, status: ConnectionStatus) => void;
  setSessionUid: (id: string, sessionUid: string) => void;
  clearSensitiveData: (id: string) => void;
  openRecording: (params: Omit<RecordingView, "shown">) => void;
  showRecording: (id: string) => void;
  closeRecording: (id: string) => void;
  moveWindow: (id: string, to: number) => void;
}

/**
 * The history state of a navigation that lands with the terminal id in view. The page reached
 * shows it only while it is still the restore pending in the store, so returning to that entry
 * later through the browser's history does not bring the terminal back.
 */
export function restoringTerminal(id: string) {
  return { restoreTerminal: id };
}

/**
 * The terminal id a navigation's history state asks to show, as restoringTerminal writes it, or
 * null when the state carries none.
 */
export function restoredTerminalOf(state: unknown): string | null {
  if (typeof state !== "object" || state === null) return null;
  const id = (state as { restoreTerminal?: unknown }).restoreTerminal;
  return typeof id === "string" ? id : null;
}

/**
 * The open terminals and recordings in the order their tabs stand, by id. The two kinds share one
 * order, so a recording can be dragged between terminals and the reverse. Anything open but
 * missing from the stored order goes at the end, so the tabs stay whole even when sessions or
 * recordings are set without it, as tests do.
 */
export function orderedWindows(
  state: Pick<TerminalState, "sessions" | "recordings" | "windowOrder">,
): string[] {
  const open = [
    ...state.sessions.map((s) => s.id),
    ...state.recordings.map((r) => r.id),
  ];
  const isOpen = new Set(open);
  const ordered = state.windowOrder.filter((id) => isOpen.has(id));
  const isOrdered = new Set(ordered);
  return [...ordered, ...open.filter((id) => !isOrdered.has(id))];
}

const keptSession = (s: TerminalSession) => ({
  id: s.id,
  deviceUid: s.deviceUid,
  deviceName: s.deviceName,
  username: s.username,
  record: s.record,
  tenant: s.tenant,
  sessionUid: s.sessionUid,
  state: s.state,
  owner: s.owner,
  container: s.container,
});

type KeptTerminals = {
  sessions: ReturnType<typeof keptSession>[];
  windowOrder: string[];
};

function keptTerminals(state: TerminalState): KeptTerminals {
  const user = storedUserId();
  const sessions = state.sessions
    .filter(
      (s) =>
        user &&
        s.owner === user &&
        (s.sessionUid || s.container?.logs) &&
        s.connectionStatus !== "disconnected",
    )
    .map(keptSession);
  const kept = new Set(sessions.map((s) => s.id));
  return {
    sessions,
    windowOrder: orderedWindows(state).filter((id) => kept.has(id)),
  };
}

const withoutWindow = (order: string[], id: string) =>
  order.filter((w) => w !== id);

function bringForward(
  state: Pick<TerminalState, "sessions" | "recordings">,
  forward: { session?: string; recording?: string },
): Pick<TerminalState, "sessions" | "recordings"> {
  return {
    sessions: state.sessions.map((s) =>
      s.id === forward.session || s.state === "minimized"
        ? s
        : { ...s, state: "minimized" as const },
    ),
    recordings: state.recordings.map((r) =>
      r.shown === (r.id === forward.recording)
        ? r
        : { ...r, shown: r.id === forward.recording },
    ),
  };
}

function withSessionShown(
  sessions: TerminalSession[],
  id: string,
): TerminalSession[] {
  return sessions.map((s) =>
    s.id === id ? { ...s, state: "shown" as const } : s,
  );
}

/**
 * The open terminals and session recordings, the windows that stack over the page inside the
 * content frame. Several may be open at once, but at most one is in view: every action that brings
 * a terminal or a recording forward, or puts them all away, goes through bringForward, which puts
 * every other one away. Opening a terminal on a device, not one in its containers,
 * also records the device as recently used. The terminals
 * whose session started and has not ended, and the logs being followed, are kept in this tab's
 * sessionStorage, without credentials or recordings, so a reload brings them back in their order, each connecting, to
 * resume its session. Each terminal belongs to the user this tab had signed in when it opened, and
 * is kept and brought back only while that user is the one in the stored session, so a reload
 * signed out, or signed in to another account in another tab, starts without it.
 */
export const useTerminalStore = create<TerminalState>()(
  persist(
    (set, get) => ({
      sessions: [],
      recordings: [],
      windowOrder: [],
      reconnectTarget: null,
      restoreAfterNavigation: null,

      setRestoreAfterNavigation: (id) => set({ restoreAfterNavigation: id }),

      showPendingRestore: (id) => {
        const pending = get().restoreAfterNavigation;
        if (pending !== id) return false;
        set((state) => {
          const shown = bringForward(state, { session: pending });
          return {
            restoreAfterNavigation: null,
            recordings: shown.recordings,
            sessions: withSessionShown(shown.sessions, pending),
          };
        });
        return true;
      },

      open: (params, id = generateRandomUUID()) => {
        if (!params.container)
          useRecentDevicesStore
            .getState()
            .record(params.deviceUid, params.deviceName);
        set((state) => {
          const shown = bringForward(state, { session: id });
          return {
            reconnectTarget: null,
            recordings: shown.recordings,
            windowOrder: [...orderedWindows(state), id],
            sessions: [
              ...shown.sessions,
              {
                ...params,
                id,
                owner: useAuthStore.getState().userId,
                state: "shown",
                connectionStatus: "connecting",
              },
            ],
          };
        });
      },

      enterContainer: (device, container) => {
        const open = get().sessions.find(
          (s) =>
            s.deviceUid === device.uid &&
            s.container?.id === container.id &&
            !!s.container.logs === !!container.logs &&
            s.connectionStatus !== "disconnected",
        );
        if (open) {
          get().restore(open.id);
          return;
        }
        get().open({
          deviceUid: device.uid,
          deviceName: device.name,
          container,
          username: "",
          password: "",
          tenant: useAuthStore.getState().tenant ?? undefined,
        });
      },

      minimizeAll: () => {
        set((state) => bringForward(state, {}));
      },

      restore: (id) => {
        set((state) => {
          const shown = bringForward(state, { session: id });
          return {
            ...shown,
            sessions: withSessionShown(shown.sessions, id),
          };
        });
      },

      close: (id) => {
        set((state) => ({
          sessions: state.sessions.filter((s) => s.id !== id),
          windowOrder: withoutWindow(state.windowOrder, id),
        }));
      },

      closeAndReconnect: (id) => {
        set((state) => {
          const session = state.sessions.find((s) => s.id === id);
          if (!session) return state;
          if (session.container) {
            const again = generateRandomUUID();
            return {
              sessions: state.sessions.map((s) =>
                s.id === id
                  ? {
                      ...s,
                      id: again,
                      sessionUid: undefined,
                      connectionStatus: "connecting" as const,
                    }
                  : s,
              ),
              windowOrder: orderedWindows(state).map((w) =>
                w === id ? again : w,
              ),
            };
          }
          return {
            sessions: state.sessions.filter((s) => s.id !== id),
            windowOrder: withoutWindow(state.windowOrder, id),
            reconnectTarget: {
              deviceUid: session.deviceUid,
              deviceName: session.deviceName,
              tenant: session.tenant,
            },
          };
        });
      },

      requestConnect: (deviceUid, deviceName) => {
        set({ reconnectTarget: { deviceUid, deviceName } });
      },

      connect: (deviceUid, deviceName) => {
        const open = deviceTerminal(get().sessions, deviceUid);
        if (open) get().restore(open.id);
        else get().requestConnect(deviceUid, deviceName);
      },

      clearReconnect: () => {
        set({ reconnectTarget: null });
      },

      setConnectionStatus: (id, status) => {
        set((state) => ({
          sessions: state.sessions.map((s) =>
            s.id === id ? { ...s, connectionStatus: status } : s,
          ),
        }));
      },

      setSessionUid: (id, sessionUid) => {
        set((state) => ({
          sessions: state.sessions.map((s) =>
            s.id === id ? { ...s, sessionUid } : s,
          ),
        }));
      },

      clearSensitiveData: (id) => {
        set((state) => ({
          sessions: state.sessions.map((s) =>
            s.id === id
              ? {
                  ...s,
                  privateKey: undefined,
                  passphrase: undefined,
                  password: "",
                }
              : s,
          ),
        }));
      },

      openRecording: (params) => {
        set((state) => {
          const opened = state.recordings.some((r) => r.id === params.id)
            ? state.recordings.map((r) =>
                r.id === params.id ? { ...params, shown: r.shown } : r,
              )
            : [...state.recordings, { ...params, shown: false }];
          return {
            ...bringForward(
              { sessions: state.sessions, recordings: opened },
              { recording: params.id },
            ),
            windowOrder: state.recordings.some((r) => r.id === params.id)
              ? state.windowOrder
              : [...orderedWindows(state), params.id],
          };
        });
      },

      showRecording: (id) => {
        set((state) => bringForward(state, { recording: id }));
      },

      closeRecording: (id) => {
        set((state) => ({
          recordings: state.recordings.filter((r) => r.id !== id),
          windowOrder: withoutWindow(state.windowOrder, id),
        }));
      },

      moveWindow: (id, to) => {
        set((state) => {
          const order = orderedWindows(state).map((w) => ({ id: w }));
          const moved = moveById(order, id, to);
          return moved === order
            ? state
            : { windowOrder: moved.map((w) => w.id) };
        });
      },
    }),
    {
      name: "terminals",
      storage: createJSONStorage(() => sessionStorage),
      partialize: keptTerminals,
      merge: (kept, current) => {
        if (!kept) return current;
        const user = storedUserId();
        const sessions = (kept as KeptTerminals).sessions.filter(
          (s) => user && s.owner === user,
        );
        const restored = new Set(sessions.map((s) => s.id));
        return {
          ...current,
          windowOrder: (kept as KeptTerminals).windowOrder.filter((id) =>
            restored.has(id),
          ),
          sessions: sessions.map((s) => ({
            ...s,
            password: "",
            connectionStatus: "connecting" as const,
          })),
        };
      },
    },
  ),
);

/**
 * Whether a terminal or a recording is in view, covering the page. While it holds the layout
 * slides the frame over the sidebar and the tab strip marks no context tab active; both read it
 * here so they cannot disagree.
 */
export function useWindowShown() {
  return useTerminalStore(
    (s) =>
      s.sessions.some((session) => session.state === "shown") ||
      s.recordings.some((recording) => recording.shown),
  );
}

/**
 * The open terminals and recordings in tab order, by id, as orderedWindows reads it from the
 * store. The array keeps its identity until the order itself changes.
 */
export function useOrderedWindows() {
  return useTerminalStore(useShallow(orderedWindows));
}
