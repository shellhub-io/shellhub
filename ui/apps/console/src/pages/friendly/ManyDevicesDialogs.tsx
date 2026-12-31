import { useMutation } from "@tanstack/react-query";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { apiErrorMessage, isSdkError } from "@/api/errors";
import { deleteDeviceMutation, pushTagToDevice } from "@/client";
import AskDialog from "@/components/friendly/AskDialog";
import type { NormalizedDevice } from "@/hooks/useDevices";
import {
  DEVICE_ROW_QUERIES,
  DEVICE_STATUS_QUERIES,
  useInvalidateByIds,
} from "@/hooks/useInvalidateQueries";
import { ensureTag } from "@/hooks/useTagRequests";
import type { Picked } from "./DeviceTable";
import { inTurn, isTooSoon } from "./inTurn";
import TagChoices, { MAX_DEVICE_TAGS } from "./TagChoices";

interface ManyProps {
  devices: NormalizedDevice[];
  onClose: () => void;
  onDone: (left: Picked) => void;
}

interface Left {
  device: NormalizedDevice;
  reason: string;
}

class TooManyTags extends Error {}

function reasonFor(error: unknown): string {
  if (isTooSoon(error))
    return "The server is refusing this many requests. Try again in a few minutes.";
  if (error instanceof TooManyTags)
    return `It would have more than ${MAX_DEVICE_TAGS} tags.`;
  return apiErrorMessage(error);
}

function count(devices: unknown[]): string {
  return devices.length === 1 ? "1 device" : `${devices.length} devices`;
}

function RunMany({
  title,
  busyTitle,
  leftTitle,
  label,
  tone,
  ready = true,
  devices,
  before,
  send,
  refresh,
  onClose,
  onDone,
  children,
}: ManyProps & {
  title: string;
  busyTitle: string;
  leftTitle: (left: string) => string;
  label: string;
  tone: "go" | "bad";
  ready?: boolean;
  before?: () => Promise<unknown>;
  send: (device: NormalizedDevice) => Promise<unknown>;
  refresh: () => Promise<unknown>;
  children: ReactNode;
}) {
  const [total] = useState(devices.length);
  const [done, setDone] = useState<number | null>(null);
  const [left, setLeft] = useState<Left[]>([]);
  const [failure, setFailure] = useState<string | null>(null);
  const running = useRef<AbortController | null>(null);

  useEffect(() => () => running.current?.abort(), []);

  const run = async () => {
    const control = new AbortController();
    running.current = control;
    setFailure(null);
    setDone(0);
    try {
      await before?.();
    } catch (error) {
      running.current = null;
      setFailure(apiErrorMessage(error));
      setDone(null);
      return;
    }
    const failed: Left[] = [];
    let stoppedBy: string | null = null;
    const notTried = await inTurn(devices, {
      signal: control.signal,
      send,
      onProgress: setDone,
      onFailure: (device, error) => {
        const reason = reasonFor(error);
        failed.push({ device, reason });
        const hopeless =
          isTooSoon(error) || (isSdkError(error) && error.status === 403);
        if (hopeless) stoppedBy = reason;
        return hopeless;
      },
    });
    await refresh();
    running.current = null;
    const still = [...failed.map(({ device }) => device), ...notTried];
    onDone(new Map(still.map((device) => [device.uid, device])));
    if (failed.length === 0) {
      onClose();
      return;
    }
    const reason: string | null = stoppedBy;
    setLeft([
      ...failed,
      ...(reason ? notTried.map((device) => ({ device, reason })) : []),
    ]);
    setDone(null);
  };

  if (left.length > 0)
    return (
      <AskDialog
        title={leftTitle(count(left))}
        onClose={onClose}
        actions={
          <button type="button" className="friendly-button" onClick={onClose}>
            Close
          </button>
        }
      >
        <ul className="friendly-rows mt-2 max-h-72 overflow-y-auto">
          {left.map(({ device, reason }) => (
            <li key={device.uid} className="py-2.5">
              <p className="break-words font-medium text-text-primary">
                {device.name}
              </p>
              <p className="text-sm">{reason}</p>
            </li>
          ))}
        </ul>
      </AskDialog>
    );

  const busy = done !== null;
  const close = () => {
    if (running.current) running.current.abort();
    else onClose();
  };

  return (
    <AskDialog
      title={busy ? busyTitle : title}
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
              data-tone={tone}
              disabled={!ready}
              onClick={() => void run()}
            >
              {label}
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
            max={total}
          />
          <p className="mt-2">
            {done} of {total}
          </p>
        </>
      ) : (
        children
      )}
      {failure && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {failure}
        </p>
      )}
    </AskDialog>
  );
}

/**
 * Confirms and removes several devices, one request at a time. Closing it while it runs stops after
 * the request under way. onDone gets the ones still there, refused or not tried, and the dialog
 * stays to name the refused ones and why.
 */
export function RemoveManyDialog(props: ManyProps) {
  const remove = useMutation(deleteDeviceMutation());
  const refresh = useInvalidateByIds(...DEVICE_STATUS_QUERIES);

  return (
    <RunMany
      {...props}
      title={`Remove ${count(props.devices)}?`}
      busyTitle="Removing them…"
      leftTitle={(left) => `${left} could not be removed`}
      label="Remove"
      tone="bad"
      send={({ uid }) => remove.mutateAsync({ path: { uid } })}
      refresh={refresh}
    >
      <p>
        Nobody can connect to them after that. To bring one back, it has to be
        added again.
      </p>
    </RunMany>
  );
}

/**
 * Adds tags to several devices, creating the new ones first, and keeps the tags each has. A device
 * that would go over the limit is left as it was. onDone gets the ones that did not get the tags,
 * and the dialog stays to name the refused ones and why.
 */
export function TagManyDialog(props: ManyProps) {
  const refresh = useInvalidateByIds(...DEVICE_ROW_QUERIES, "getTags");
  const [tags, setTags] = useState<string[]>([]);

  const tag = async ({ uid, tags: has }: NormalizedDevice) => {
    const missing = tags.filter((name) => !has.includes(name));
    if (has.length + missing.length > MAX_DEVICE_TAGS) throw new TooManyTags();
    for (const name of missing)
      await pushTagToDevice({ path: { uid, name }, throwOnError: true });
  };

  return (
    <RunMany
      {...props}
      title={`Add tags to ${count(props.devices)}`}
      busyTitle="Adding the tags…"
      leftTitle={(left) => `${left} did not get the tags`}
      label="Add tags"
      tone="go"
      ready={tags.length > 0}
      before={() => Promise.all(tags.map(ensureTag))}
      send={tag}
      refresh={refresh}
    >
      <div className="mt-4">
        <TagChoices value={tags} onChange={setTags} />
      </div>
    </RunMany>
  );
}
