import { ClockIcon } from "@heroicons/react/24/outline";
import { useState } from "react";
import { Link } from "react-router-dom";
import type { ProvisioningKey } from "@/client";
import ActionDialog from "@/components/common/ActionDialog";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import Breadcrumb from "@/components/common/Breadcrumb";
import DistroIcon from "@/components/common/DistroIcon";
import SearchField from "@/components/common/fields/SearchField";
import PageHeader from "@/components/common/PageHeader";
import PageLoader from "@/components/common/PageLoader";
import Pagination from "@/components/common/Pagination";
import RestrictedAction from "@/components/common/RestrictedAction";
import Face from "@/components/friendly/Face";
import Section from "@/components/friendly/Section";
import {
  useWaitingCount,
  useWaitingDevices,
  WAITING_PER_PAGE,
  type WaitingSort,
} from "@/components/friendly/useWaitingDevices";
import { useActionDialog, type EntityOperation } from "@/hooks/useActionDialog";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useDeviceActionRunner } from "@/hooks/useDeviceActionRunner";
import { useDevices, type NormalizedDevice } from "@/hooks/useDevices";
import { useProvisioningKeys } from "@/hooks/useProvisioningKeyRequests";
import { nearestCity } from "@/pages/device-map/nearestCity";
import {
  provisioningKeyActivityPath,
  resolveEnrollmentSource,
} from "@/pages/provisioning-keys/helpers";
import { formatRelative } from "@/utils/date";
import AcceptManyDialog, { type LeftWaiting } from "./AcceptManyDialog";
import DeviceTable, { type Picked } from "./DeviceTable";
import StillWaiting from "./StillWaiting";
import WaitingSortMenu from "./WaitingSortMenu";

const REFRESH_MS = 5000;
const REJECTED_SHOWN = 10;

type Decide = (device: NormalizedDevice, operation: EntityOperation) => void;

function cityOf({ position }: NormalizedDevice): string | undefined {
  const { latitude, longitude } = position ?? {};
  if (!latitude && !longitude) return undefined;
  const [lat, lon] = [latitude ?? 0, longitude ?? 0];
  return nearestCity([lon, lat, lon, lat]);
}

function KeyUsed({
  device,
  provisioningKeys,
}: {
  device: NormalizedDevice;
  provisioningKeys: ProvisioningKey[];
}) {
  const keyId = device.provisioning_key_id;
  const source = resolveEnrollmentSource(keyId, provisioningKeys);

  if (source?.kind === "legacy") return "with the tenant ID";
  if (source?.kind === "pairing") return "with a pairing code";
  if (!source || !keyId) return null;
  return (
    <>
      with key{" "}
      <Link to={provisioningKeyActivityPath(keyId)} className="friendly-link">
        {source.name}
      </Link>
    </>
  );
}

function Decision({
  device,
  decide,
}: {
  device: NormalizedDevice;
  decide: Decide;
}) {
  return (
    <>
      <RestrictedAction permission="DeviceStatusUpdate">
        <button
          type="button"
          className="friendly-button"
          data-tone="sheet"
          aria-label={`Reject ${device.name}`}
          onClick={() => decide(device, "reject")}
        >
          Reject
        </button>
      </RestrictedAction>
      <RestrictedAction permission="DeviceStatusUpdate">
        <button
          type="button"
          className="friendly-button"
          aria-label={`Accept ${device.name}`}
          onClick={() => decide(device, "accept")}
        >
          Accept
        </button>
      </RestrictedAction>
    </>
  );
}

function RejectedDevices({
  devices,
  decide,
}: {
  devices: NormalizedDevice[];
  decide: Decide;
}) {
  if (devices.length === 0) return null;

  return (
    <Section title="Rejected">
      <ul className="friendly-rows">
        {devices.map((device) => (
          <li key={device.uid} className="flex items-center gap-3 py-3">
            <DistroIcon
              id={device.info?.id ?? ""}
              className="text-xl leading-none text-text-muted"
            />
            <span className="min-w-0 flex-1 truncate text-text-secondary">
              {device.name}
            </span>
            <RestrictedAction permission="DeviceStatusUpdate">
              <button
                type="button"
                className="friendly-link text-sm"
                aria-label={`Accept ${device.name}`}
                onClick={() => decide(device, "accept")}
              >
                Accept after all
              </button>
            </RestrictedAction>
          </li>
        ))}
      </ul>
    </Section>
  );
}

/**
 * The devices waiting to join the namespace, whichever way they came, each with what helps tell
 * whether it is one's own: its system, address, nearest city and the provisioning key it used. It
 * is read again every few seconds, so one that asks meanwhile shows up. The ones rejected last are
 * under them, to be accepted after all. More than one can be searched by name,
 * sorted, and picked to be accepted together.
 */
export default function PendingDevices() {
  const [page, setPage] = useState(1);
  const [text, setText] = useState("");
  const [sort, setSort] = useState<WaitingSort>("newest");
  const search = useDebouncedValue(text.trim());
  const waiting = useWaitingCount();
  const { devices, totalCount, isLoading, error } = useWaitingDevices({
    page,
    search,
    sort,
    refetchInterval: REFRESH_MS,
  });
  const { devices: rejected } = useDevices({
    status: "rejected",
    perPage: REJECTED_SHOWN,
  });
  const { provisioningKeys } = useProvisioningKeys();
  const [picked, setPicked] = useState<Picked>(new Map());
  const [acceptingMany, setAcceptingMany] = useState(false);
  const [left, setLeft] = useState<LeftWaiting[]>([]);
  const dialog = useActionDialog({
    onSuccess: () => {
      const uid = dialog.action?.entity.uid;
      setPicked(new Map([...picked].filter(([id]) => id !== uid)));
      setLeft(left.filter(({ device }) => device.uid !== uid));
    },
  });
  const runAction = useDeviceActionRunner();
  const lastPage = Math.max(1, Math.ceil(totalCount / WAITING_PER_PAGE));

  if (!isLoading && page > lastPage) setPage(lastPage);

  return (
    <div className="pb-8">
      <Breadcrumb
        items={[
          { label: "Devices", to: "/devices" },
          { label: "Waiting for approval" },
        ]}
      />
      <PageHeader
        icon={<ClockIcon />}
        title={
          waiting === 0
            ? "Waiting for approval"
            : waiting === 1
              ? "A device is waiting for your approval"
              : `${waiting} devices are waiting for your approval`
        }
        description={
          waiting === 1
            ? "Do you recognize it? Accepted devices can be accessed and managed by your team."
            : "Do you recognize them? Accepted devices can be accessed and managed by your team."
        }
      />

      {(waiting > 1 || text !== "") && (
        <div className="mb-5 flex items-center gap-2">
          <SearchField
            full
            className="min-w-0 flex-1"
            toolbar
            value={text}
            onChange={(value) => {
              setText(value);
              setPage(1);
            }}
            placeholder="Search by name"
            aria-label="Search waiting devices by name"
          />
          <WaitingSortMenu
            sort={sort}
            onChange={(next) => {
              setSort(next);
              setPage(1);
            }}
          />
        </div>
      )}

      <ApiErrorCallout error={error} />

      <StillWaiting
        left={left}
        provisioningKeys={provisioningKeys}
        onDismiss={() => setLeft([])}
      />

      {isLoading ? (
        <PageLoader label="Loading devices" />
      ) : devices.length > 0 ? (
        <DeviceTable
          label="Waiting devices"
          devices={devices}
          picked={picked}
          onPick={setPicked}
          pickedActions={
            <RestrictedAction permission="DeviceStatusUpdate">
              <button
                type="button"
                className="friendly-button"
                data-tone="go"
                onClick={() => setAcceptingMany(true)}
              >
                Accept {picked.size} selected
              </button>
            </RestrictedAction>
          }
          columns={[
            {
              key: "mac",
              header: "MAC",
              render: ({ identity }) => (
                <span className="whitespace-nowrap text-text-primary">
                  {identity?.mac || "Unknown"}
                </span>
              ),
            },
            {
              key: "from",
              header: "From",
              render: (device) => {
                const city = cityOf(device);
                return (
                  <div className="whitespace-nowrap">
                    <p className="text-text-primary">
                      {device.remote_addr || "Unknown"}
                    </p>
                    {city && (
                      <p className="text-sm text-text-muted">near {city}</p>
                    )}
                  </div>
                );
              },
            },
            {
              key: "asked",
              header: "Asked",
              render: (device) => (
                <div className="whitespace-nowrap">
                  <p className="text-text-primary">
                    {formatRelative(device.created_at)}
                  </p>
                  <p className="text-sm text-text-muted">
                    <KeyUsed
                      device={device}
                      provisioningKeys={provisioningKeys}
                    />
                  </p>
                </div>
              ),
            },
          ]}
          actions={(device) => (
            <Decision device={device} decide={dialog.requestAction} />
          )}
        />
      ) : (
        !error && (
          <div className="flex flex-col items-center py-16 text-center">
            <Face mood={search ? "wait" : "sleep"} size={68} />
            <p className="mt-4 text-lg font-semibold text-text-primary">
              {search
                ? "No waiting device matches this search."
                : "No device is waiting."}
            </p>
            {search ? (
              <button
                type="button"
                className="friendly-link mt-1"
                onClick={() => setText("")}
              >
                Show all that wait
              </button>
            ) : (
              <Link to="/devices" className="friendly-link mt-1">
                See your devices
              </Link>
            )}
          </div>
        )
      )}

      {lastPage > 1 && (
        <Pagination
          page={page}
          totalPages={lastPage}
          totalCount={totalCount}
          itemLabel="device"
          onPageChange={setPage}
        />
      )}

      <RejectedDevices devices={rejected} decide={dialog.requestAction} />

      {acceptingMany && (
        <AcceptManyDialog
          devices={[...picked.values()]}
          onClose={() => setAcceptingMany(false)}
          onDone={(waitingStill, notTried) => {
            setLeft(waitingStill);
            setPicked(new Map(notTried.map((device) => [device.uid, device])));
            setAcceptingMany(false);
          }}
        />
      )}

      {dialog.action && (
        <ActionDialog
          key={dialog.actionKey}
          action={dialog.action}
          onClose={dialog.close}
          onSuccess={dialog.handleSuccess}
          entityType="device"
          runAction={runAction}
        />
      )}
    </div>
  );
}
