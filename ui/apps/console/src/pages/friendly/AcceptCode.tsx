import { useState, type ReactNode } from "react";
import { isSdkError } from "@/api/errors";
import PageLoader from "@/components/common/PageLoader";
import {
  useAcceptDevicePairing,
  useResolveDeviceCode,
} from "@/hooks/useDeviceCode";
import { useAcceptDevice } from "@/hooks/useDeviceRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useReplacedDevice } from "@/hooks/useReplacedDevice";
import { useAuthStore } from "@/stores/authStore";
import {
  getAcceptErrorMessage,
  isReplaceForbidden,
  replacementToConfirm,
} from "@/utils/acceptErrors";
import { isSubscriptionBlocked } from "@/utils/billing";
import { formatPairingCode } from "@/utils/pairingCode";

function Refusal({
  children,
  onRestart,
}: {
  children: ReactNode;
  onRestart: () => void;
}) {
  return (
    <div>
      <p role="alert" className="text-text-primary">
        {children}
      </p>
      <button
        type="button"
        className="friendly-button mt-3"
        onClick={onRestart}
      >
        Try another code
      </button>
    </div>
  );
}

/**
 * Accepts the device behind a code into the current namespace: it shows which device the code
 * belongs to, and one button lets it in. A device that would take the place of an offline one says
 * so first, and the button then replaces that one. onAccepted gets the device's uid, and onRestart
 * is called when the user gives this code up.
 */
export default function AcceptCode({
  code,
  onAccepted,
  onRestart,
}: {
  code: string;
  onAccepted: (uid: string) => void;
  onRestart: () => void;
}) {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const { namespace } = useCurrentNamespace();
  const canSubscribe = useHasPermission("BillingCreateSubscription");
  const canRemove = useHasPermission("DeviceRemove");
  const { device, isLoading, error } = useResolveDeviceCode(code);
  const acceptPairing = useAcceptDevicePairing();
  const acceptDevice = useAcceptDevice();
  const [toConfirm, setToConfirm] = useState("");
  const [forbidden, setForbidden] = useState(false);
  const [refusal, setRefusal] = useState("");

  const registered = device?.kind === "device" && device.tenant_id === tenant;
  const { replaced, acceptBlocked, blockedMessage } = useReplacedDevice(
    registered && device.status !== "accepted" ? (device.uid ?? "") : "",
  );

  if (isLoading) return <PageLoader label="Looking the code up" />;
  if (error || !device)
    return (
      <Refusal onRestart={onRestart}>
        {isSdkError(error) && error.status === 404 ? (
          <>
            This code is wrong or has expired. Run{" "}
            <code>shellhub-agent pair</code> on the device to get a new one.
          </>
        ) : (
          "Could not look this code up. Check your connection."
        )}
      </Refusal>
    );
  if (device.kind === "device" && !registered)
    return (
      <Refusal onRestart={onRestart}>
        This device is waiting in another namespace. Accept it from there.
      </Refusal>
    );
  if (device.status === "accepted")
    return (
      <Refusal onRestart={onRestart}>
        <b className="font-semibold">{device.name}</b> is already in{" "}
        {namespace?.name}.
      </Refusal>
    );

  const replacing = replaced?.name ?? toConfirm;
  const pending = acceptPairing.isPending || acceptDevice.isPending;

  const accept = async () => {
    setRefusal("");
    try {
      if (registered) {
        await acceptDevice.mutateAsync({
          path: { uid: device.uid ?? "" },
          ...(replacing ? { body: { replace: true } } : {}),
        });
        onAccepted(device.uid ?? "");
      } else {
        const { uid } = await acceptPairing.mutateAsync({
          path: { code },
          body: { tenant_id: tenant, ...(replacing ? { replace: true } : {}) },
        });
        onAccepted(uid ?? "");
      }
    } catch (err) {
      const name = replacing ? "" : replacementToConfirm(err);
      if (name) {
        setToConfirm(name);
        return;
      }
      setForbidden(isReplaceForbidden(err));
      setRefusal(
        getAcceptErrorMessage(
          err,
          isSubscriptionBlocked(namespace?.billing),
          canSubscribe,
        ),
      );
    }
  };

  const message = refusal || blockedMessage;

  return (
    <div className="max-w-xl">
      <p className="break-words text-lg text-text-primary">
        <b className="font-semibold">
          <bdi>{device.name}</bdi>
        </b>{" "}
        wants to join <b className="font-semibold">{namespace?.name}</b>
      </p>
      <p className="text-text-secondary">
        {[device.info?.pretty_name, device.identity?.mac]
          .filter(Boolean)
          .join(" · ")}
      </p>
      <p className="text-sm text-text-secondary">
        Check that it shows the code{" "}
        <code className="text-text-primary">{formatPairingCode(code)}</code>.
      </p>
      {replacing && (
        <p role="alert" className="mt-3 text-accent-yellow">
          <b className="font-semibold">{replacing}</b> is offline and has the
          same identity or key.{" "}
          {canRemove
            ? "This device takes its name and sessions, and its record is deleted."
            : "Accepting would replace it, which only a member allowed to remove devices can do."}
        </p>
      )}
      {message && (
        <p role="alert" className="mt-3 text-accent-red">
          {message}
        </p>
      )}
      <div className="mt-4 flex flex-wrap gap-2">
        <button
          type="button"
          className="friendly-button"
          data-tone="go"
          disabled={
            pending ||
            forbidden ||
            (registered && acceptBlocked) ||
            (!!replacing && !canRemove)
          }
          onClick={() => void accept()}
        >
          {pending
            ? "Accepting…"
            : replacing
              ? `Replace ${replacing}`
              : "Accept"}
        </button>
        <button
          type="button"
          className="friendly-button"
          disabled={pending}
          onClick={onRestart}
        >
          Not this one
        </button>
      </div>
    </div>
  );
}
