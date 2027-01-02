import { isSdkError } from "@/api/errors";
import { followDeviceContainerLogs } from "@/client";
import { useAuthStore } from "@/stores/authStore";
import {
  containerFailure,
  type TerminalConnection,
  type TerminalConnectionEvents,
} from "./terminalConnection";

function namespaceActive(tenant: string, signal: AbortSignal) {
  return new Promise<void>((resolve) => {
    const settle = () => {
      unsubscribe();
      resolve();
    };
    const unsubscribe = useAuthStore.subscribe((state) => {
      if (state.tenant === tenant) settle();
    });
    signal.addEventListener("abort", settle, { once: true });
  });
}

/**
 * Follows a container's log as a terminal that takes no input, from its last lines on. It reads as fast
 * as output settles, and waits while the active namespace is not tenant, the container's. It ends as
 * stopped when the container stops, as interrupted when the log breaks off, and as containerFailure says
 * when the server refuses the request. It is not resumed.
 */
export function openLogConnection(
  {
    deviceUid,
    containerId,
    tenant,
  }: { deviceUid: string; containerId: string; tenant?: string },
  on: Pick<TerminalConnectionEvents, "status" | "reconnecting" | "end"> & {
    output: (bytes: Uint8Array) => Promise<void>;
  },
): TerminalConnection {
  const stop = new AbortController();

  const follow = async () => {
    if (tenant && useAuthStore.getState().tenant !== tenant) {
      on.reconnecting("otherNamespace");
      await namespaceActive(tenant, stop.signal);
      if (stop.signal.aborted) return;
      on.reconnecting(null);
    }

    const { data } = await followDeviceContainerLogs({
      path: { uid: deviceUid, id: containerId },
      parseAs: "stream",
      signal: stop.signal,
      throwOnError: true,
    });
    if (stop.signal.aborted) return;
    on.status("connected");

    const reader = (data as unknown as ReadableStream<Uint8Array>).getReader();
    for (;;) {
      const { done, value } = await reader.read();
      if (stop.signal.aborted) return;
      if (done) break;
      await on.output(value);
      if (stop.signal.aborted) return;
    }
    on.status("disconnected");
    on.end({ reason: "stopped" });
  };

  follow().catch((error: unknown) => {
    if (stop.signal.aborted) return;
    on.status("disconnected");
    on.end(
      isSdkError(error) ? containerFailure(error) : { reason: "interrupted" },
    );
    stop.abort();
  });

  return {
    input: () => undefined,
    resize: () => undefined,
    answerApproval: () => undefined,
    close: () => stop.abort(),
  };
}
