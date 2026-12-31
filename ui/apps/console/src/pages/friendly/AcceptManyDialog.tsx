import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { isSdkError } from "@/api/errors";
import { acceptDeviceMutation } from "@/client";
import AskDialog from "@/components/friendly/AskDialog";
import type { NormalizedDevice } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import {
  DEVICE_STATUS_QUERIES,
  useInvalidateByIds,
} from "@/hooks/useInvalidateQueries";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import {
  getAcceptErrorMessage,
  isKeyExhausted,
  replacementToConfirm,
} from "@/utils/acceptErrors";
import { isSubscriptionBlocked } from "@/utils/billing";
import { inTurn, isTooSoon } from "./inTurn";

/**
 * A device that accepting many left waiting, and why. exhaustedKey is the provisioning key it used,
 * when the reason is that the key reached its usage limit.
 */
export interface LeftWaiting {
  device: NormalizedDevice;
  reason: string;
  exhaustedKey?: string;
}

/**
 * Confirms and accepts several devices, one request at a time, slowing down when the server asks to.
 * One that would replace an offline device is never accepted here, since that deletes a record: it is
 * left for its own Accept. Reaching the device limit stops the run, and so does closing the dialog,
 * after the request under way. onDone gets the ones left waiting and why, and the ones a stop by the
 * user left untried.
 */
export default function AcceptManyDialog({
  devices,
  onClose,
  onDone,
}: {
  devices: NormalizedDevice[];
  onClose: () => void;
  onDone: (left: LeftWaiting[], notTried: NormalizedDevice[]) => void;
}) {
  const { namespace } = useCurrentNamespace();
  const canSubscribe = useHasPermission("BillingCreateSubscription");
  const accept = useMutation(acceptDeviceMutation());
  const refresh = useInvalidateByIds(...DEVICE_STATUS_QUERIES);
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(0);
  const running = useRef<AbortController | null>(null);

  useEffect(() => () => running.current?.abort(), []);

  const reasonFor = (error: unknown) => {
    if (isTooSoon(error))
      return "The server is refusing this many requests. Try again in a few minutes.";
    if (isKeyExhausted(error))
      return "The provisioning key they used reached its limit.";
    const replaced = replacementToConfirm(error);
    return replaced
      ? `It would take the place of ${replaced}. Accept it on its own to confirm.`
      : getAcceptErrorMessage(
          error,
          isSubscriptionBlocked(namespace?.billing),
          canSubscribe,
        );
  };

  const acceptAll = async () => {
    const run = new AbortController();
    running.current = run;
    setBusy(true);
    const left: LeftWaiting[] = [];
    let stoppedBy: string | null = null;
    const notTried = await inTurn(devices, {
      signal: run.signal,
      send: (device) => accept.mutateAsync({ path: { uid: device.uid } }),
      onProgress: setDone,
      onFailure: (device, error) => {
        const reason = reasonFor(error);
        left.push({
          device,
          reason,
          exhaustedKey: isKeyExhausted(error)
            ? device.provisioning_key_id
            : undefined,
        });
        const hopeless =
          isTooSoon(error) || (isSdkError(error) && error.status === 402);
        if (hopeless) stoppedBy = reason;
        return hopeless;
      },
    });
    await refresh();
    if (stoppedBy === null) {
      onDone(left, notTried);
      return;
    }
    const reason: string = stoppedBy;
    onDone([...left, ...notTried.map((device) => ({ device, reason }))], []);
  };

  const several = devices.length > 1;
  const close = () => {
    if (running.current) running.current.abort();
    else onClose();
  };

  return (
    <AskDialog
      title={
        busy
          ? several
            ? "Accepting them…"
            : "Accepting it…"
          : several
            ? `Accept ${devices.length} devices?`
            : `Accept ${devices[0].name}?`
      }
      onClose={close}
      actions={
        <>
          <button type="button" className="friendly-button" onClick={close}>
            {busy ? "Stop" : "Not now"}
          </button>
          {!busy && (
            <button
              type="button"
              className="friendly-button"
              data-tone="go"
              onClick={() => void acceptAll()}
            >
              Accept
            </button>
          )}
        </>
      }
    >
      {busy ? (
        <>
          <progress
            aria-label="Devices dealt with"
            className="friendly-progress mt-5"
            value={done}
            max={devices.length}
          />
          <p className="mt-2">
            {done} of {devices.length}
          </p>
        </>
      ) : (
        <p>
          Your team will be able to access and manage {several ? "them" : "it"}{" "}
          remotely.
        </p>
      )}
    </AskDialog>
  );
}
