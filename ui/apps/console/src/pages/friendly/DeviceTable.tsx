import { useId, type ReactNode } from "react";
import { Link } from "react-router-dom";
import DataTable, { type Column } from "@/components/common/DataTable";
import DistroIcon from "@/components/common/DistroIcon";
import CheckboxField from "@/components/common/fields/CheckboxField";
import type { NormalizedDevice } from "@/hooks/useDevices";
import { useIsWide } from "@/hooks/useIsDesktop";

function System({ device }: { device: NormalizedDevice }) {
  return (
    <p className="text-sm text-text-muted xl:whitespace-nowrap">
      {device.info?.pretty_name || "Unknown system"}
      {device.tags.map((tag) => (
        <span key={tag} className="ml-2 text-text-secondary">
          #{tag}
        </span>
      ))}
    </p>
  );
}

/**
 * The devices picked in a DeviceTable, by uid, which keeps those of other pages.
 */
export type Picked = ReadonlyMap<string, NormalizedDevice>;

/**
 * Devices as a table whose columns stand between the device and its buttons. On a window too narrow
 * for them each row stacks the same cells under their headings instead. A box picks each device,
 * and another the whole page. pickedActions takes the place over the table once any is picked, which
 * may be on another page, and actions gives each device's own buttons. With sort the headings of
 * sortable columns order the list, and "name" is the device's.
 */
export default function DeviceTable({
  label,
  devices,
  picked,
  onPick,
  pickedActions,
  columns,
  actions,
  sort,
  isPlaceholderData,
}: {
  label: string;
  devices: NormalizedDevice[];
  picked: Picked;
  onPick: (picked: Picked) => void;
  pickedActions: ReactNode;
  columns: Column<NormalizedDevice>[];
  actions: (device: NormalizedDevice) => ReactNode;
  sort?: {
    sortField: string;
    sortOrder: "asc" | "desc";
    onSort: (field: string) => void;
  };
  isPlaceholderData?: boolean;
}) {
  const id = useId();
  const isWide = useIsWide();
  const wholePage = devices.every(({ uid }) => picked.has(uid));

  const pick = (changed: NormalizedDevice[], on: boolean) => {
    const next = new Map(picked);
    for (const device of changed) {
      if (on) next.set(device.uid, device);
      else next.delete(device.uid);
    }
    onPick(next);
  };

  const box = (device: NormalizedDevice) => (
    <CheckboxField
      id={`${id}-${device.uid}`}
      label={`Select ${device.name}`}
      hideLabel
      checked={picked.has(device.uid)}
      onChange={(on) => pick([device], on)}
    />
  );

  return (
    <>
      <div className="sticky top-0 z-10 flex min-h-14 flex-wrap items-center gap-3 bg-surface py-1.5 pl-1 xl:px-3">
        <CheckboxField
          id={`${id}-all`}
          label={
            picked.size > 0 ? `${picked.size} selected` : "Select this page"
          }
          checked={wholePage}
          onChange={(on) => pick(devices, on)}
        />
        {picked.size > 0 && (
          <span className="ml-auto flex items-center gap-4">
            <button
              type="button"
              className="friendly-link"
              onClick={() => onPick(new Map())}
            >
              Clear
            </button>
            {pickedActions}
          </span>
        )}
      </div>
      {isWide ? (
        <div className="friendly-snug">
          <DataTable
            label={label}
            {...sort}
            isPlaceholderData={isPlaceholderData}
            columns={[
              {
                key: "name",
                header: "Device",
                sortable: true,
                render: (device) => (
                  <div className="flex items-center gap-3">
                    {box(device)}
                    <DistroIcon
                      id={device.info?.id ?? ""}
                      className="w-6 shrink-0 text-center text-2xl leading-none text-text-secondary"
                    />
                    <div className="min-w-0">
                      <Link
                        to={`/devices/${device.uid}`}
                        title={device.name}
                        className="block max-w-[10.5rem] truncate min-[1440px]:max-w-[14rem] font-semibold text-text-primary hover:underline"
                      >
                        {device.name}
                      </Link>
                      <System device={device} />
                    </div>
                  </div>
                ),
              },
              ...columns,
              {
                key: "actions",
                header: "",
                render: (device) => (
                  <div className="flex items-center justify-end gap-1.5">
                    {actions(device)}
                  </div>
                ),
              },
            ]}
            data={devices}
            rowKey={(device) => device.uid}
            rowClassName={() => "hover:bg-hover-subtle"}
          />
        </div>
      ) : (
        <ul className="friendly-rows border-t border-border">
          {devices.map((device) => (
            <li key={device.uid} className="flex gap-3 py-4">
              <div className="relative w-6 shrink-0">
                <DistroIcon
                  id={device.info?.id ?? ""}
                  className="w-6 shrink-0 text-center text-2xl leading-none text-text-secondary"
                />
                <div className="absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2">
                  {box(device)}
                </div>
              </div>
              <div className="flex min-w-0 flex-1 flex-wrap items-start gap-3">
                <div className="min-w-0 flex-1 basis-32">
                  <Link
                    to={`/devices/${device.uid}`}
                    className="block truncate font-semibold text-text-primary hover:underline"
                  >
                    {device.name}
                  </Link>
                  <System device={device} />
                  <dl className="mt-2.5 grid gap-x-6 gap-y-1.5 text-sm md:grid-cols-3">
                    {columns.map(({ key, header, render }) => (
                      <div key={key} className="max-md:flex max-md:gap-3">
                        <dt className="shrink-0 text-text-muted max-md:w-20">
                          {header}
                        </dt>
                        <dd>{render(device)}</dd>
                      </div>
                    ))}
                  </dl>
                </div>
                <div className="flex gap-2 max-sm:w-full sm:ml-auto max-sm:[&_.friendly-button]:w-full max-sm:[&_.friendly-button]:!bg-card max-sm:[&>*]:flex-1">
                  {actions(device)}
                </div>
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
