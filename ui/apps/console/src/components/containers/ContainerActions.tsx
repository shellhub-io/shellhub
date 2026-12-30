import {
  ArrowPathIcon,
  CommandLineIcon,
  DocumentTextIcon,
  PlayIcon,
  StopIcon,
} from "@heroicons/react/24/outline";
import { IconButton } from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import {
  restartDeviceContainerMutation,
  startDeviceContainerMutation,
  stopDeviceContainerMutation,
  type Container,
} from "@/client";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { containerErrorMessage, isUnregistered } from "./containerErrors";

const ICON = "w-4 h-4";
const REPORTED_WITHIN_MS = 2_500;

/**
 * A button for each thing the person may do now with a container, and why the last one failed. There is
 * none while its device is offline. The list is read again once the agent had time to report the
 * change. onUnregistered fires instead when the server wants this browser registered first.
 */
export default function ContainerActions({
  container,
  onFollow,
  onEnter,
  onUnregistered,
}: {
  container: Container;
  onFollow: () => void;
  onEnter: () => void;
  onUnregistered: () => void;
}) {
  const refresh = useInvalidateByIds("listContainers", "listHosts");
  const onSuccess = async () => {
    await new Promise((resolve) => setTimeout(resolve, REPORTED_WITHIN_MS));
    await refresh();
  };
  const onError = (error: unknown) => {
    if (isUnregistered(error)) onUnregistered();
  };
  const start = useMutation({
    ...startDeviceContainerMutation(),
    onSuccess,
    onError,
  });
  const stop = useMutation({
    ...stopDeviceContainerMutation(),
    onSuccess,
    onError,
  });
  const restart = useMutation({
    ...restartDeviceContainerMutation(),
    onSuccess,
    onError,
  });

  if (!container.device_online) return null;

  const busy = start.isPending || stop.isPending || restart.isPending;
  const error = start.error ?? stop.error ?? restart.error;
  const running = container.state === "running";
  const startable = ["created", "exited"].includes(container.state);
  const operates = container.operations.includes("operate");
  const run = (action: typeof start | typeof stop | typeof restart) => {
    for (const other of [start, stop, restart]) other.reset();
    action.mutate({ path: { uid: container.device_uid, id: container.id } });
  };

  return (
    <>
      <span className="flex justify-end gap-0.5">
        {container.operations.includes("view") && (
          <IconButton
            title="Logs"
            aria-label={`Logs of ${container.name}`}
            onClick={onFollow}
          >
            <DocumentTextIcon className={ICON} />
          </IconButton>
        )}
        {container.operations.includes("exec") && running && (
          <IconButton
            title="Terminal"
            aria-label={`Terminal in ${container.name}`}
            onClick={onEnter}
          >
            <CommandLineIcon className={ICON} />
          </IconButton>
        )}
        {operates && running && (
          <>
            <IconButton
              title="Restart"
              aria-label={`Restart ${container.name}`}
              disabled={busy}
              onClick={() => run(restart)}
            >
              <ArrowPathIcon className={ICON} />
            </IconButton>
            <IconButton
              title="Stop"
              aria-label={`Stop ${container.name}`}
              disabled={busy}
              onClick={() => run(stop)}
            >
              <StopIcon className={ICON} />
            </IconButton>
          </>
        )}
        {operates && startable && (
          <IconButton
            title="Start"
            aria-label={`Start ${container.name}`}
            disabled={busy}
            onClick={() => run(start)}
          >
            <PlayIcon className={ICON} />
          </IconButton>
        )}
      </span>
      {!!error && !isUnregistered(error) && (
        <span
          role="alert"
          className="mt-1 block max-w-xs text-right text-xs text-accent-red"
        >
          {containerErrorMessage(error)}
        </span>
      )}
    </>
  );
}
