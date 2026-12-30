import {
  ArrowDownTrayIcon,
  MapIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { IconButton, Spinner } from "@shellhub/design-system/primitives";
import { useRef, useState } from "react";
import { Link } from "react-router-dom";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DistroIcon from "@/components/common/DistroIcon";
import PageHeader from "@/components/common/PageHeader";
import Choices from "@/components/friendly/Choices";
import { presence } from "@/components/friendly/words";
import { useDeviceLocations } from "@/hooks/useDeviceRequests";
import { useEscapeKey } from "@/hooks/useEscapeKey";
import LocationsMap from "@/pages/device-map/LocationsMap";
import {
  compactCount,
  modeTotal,
  type MapArea,
  type MapMode,
  type Padding,
} from "@/pages/device-map/mapModel";
import { nearestCity } from "@/pages/device-map/nearestCity";
import { useAreaDevices } from "@/pages/device-map/useAreaDevices";
import { useMapArea } from "@/pages/device-map/useMapArea";
import { useWindowShown } from "@/stores/terminalStore";

const OPEN_ON: Padding = { top: 90, right: 90, bottom: 90, left: 90 };
const CLEAR_OF_THE_LIST: Padding = { ...OPEN_ON, right: 400 };

function onlineWords({ devices, online }: MapArea): string {
  if (online === 0) return devices === 1 ? "Offline" : "None online";
  if (online < devices) return `${compactCount(online)} online`;
  return devices === 1 ? "Online" : "All online";
}

function DevicesHere({
  area,
  onClose,
}: {
  area: MapArea;
  onClose: () => void;
}) {
  const windowShown = useWindowShown();
  useEscapeKey(onClose, !windowShown);
  const { devices, isLoading, isFetchingNextPage, error, sentinel } =
    useAreaDevices(area, "[data-devices-here]");

  return (
    <aside
      aria-label="Devices here"
      className="absolute inset-x-3 bottom-3 z-20 flex max-h-[55%] flex-col rounded-[20px] bg-surface shadow-float sm:bottom-auto sm:left-auto sm:top-3 sm:max-h-[calc(100%-1.5rem)] sm:w-80"
    >
      <header className="flex items-start gap-2 px-5 pb-2 pt-4">
        <div className="min-w-0 flex-1">
          <h2 className="text-lg font-semibold leading-tight text-text-primary">
            {area.devices === 1
              ? "1 device here"
              : `${compactCount(area.devices)} devices here`}
          </h2>
          <p className="text-sm text-text-secondary">
            {[
              nearestCity(area.bounds) && `Near ${nearestCity(area.bounds)}`,
              onlineWords(area),
            ]
              .filter(Boolean)
              .join(" · ")}
          </p>
          {area.places > 1 && (
            <p className="mt-1 text-sm text-text-muted">
              Spread over {compactCount(area.places)} places. Zoom in to tell
              them apart.
            </p>
          )}
        </div>
        <IconButton
          aria-label="Close"
          variant="ghost"
          size="sm"
          className="-mr-1.5"
          onClick={onClose}
        >
          <XMarkIcon className="h-5 w-5" />
        </IconButton>
      </header>
      <div
        data-devices-here
        className="min-h-0 flex-1 overflow-y-auto px-2 pb-2"
      >
        {error && (
          <p role="alert" className="px-3 py-2 text-sm text-accent-red">
            Could not load these devices.
          </p>
        )}
        <ul>
          {devices.map((device) => (
            <li key={device.uid}>
              <Link
                to={`/devices/${device.uid}`}
                className="flex items-center gap-3 rounded-[14px] px-3 py-2.5 hover:bg-hover-medium"
              >
                <DistroIcon
                  id={device.info?.id ?? ""}
                  className="text-xl leading-none text-text-secondary"
                />
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-medium text-text-primary">
                    {device.name}
                  </span>
                  <span className="block truncate text-sm text-text-secondary">
                    {presence(device)}
                  </span>
                </span>
                <span
                  className="friendly-dot"
                  data-state={device.online ? "on" : "off"}
                />
              </Link>
            </li>
          ))}
        </ul>
        <div ref={sentinel} aria-hidden="true" />
        {(isLoading || isFetchingNextPage) && (
          <div className="flex justify-center py-3">
            <Spinner size="sm" />
          </div>
        )}
      </div>
    </aside>
  );
}

/**
 * The page at /dashboard/map in the friendly interface: the devices on a world map, all of them or
 * only those online or offline. Picking a spot lists the devices there, each leading to its page,
 * and the URL keeps the spot as useMapArea describes; changing which devices show drops the spot.
 * Save as image downloads the map as drawn. Devices with no known position are left out.
 */
export default function DeviceMap() {
  const [mode, setMode] = useState<MapMode>("all");
  const { locations, source, isLoading, read, error } = useDeviceLocations();
  const { area, pick } = useMapArea(locations, read);

  const picture = useRef<(() => Promise<Blob | null>) | null>(null);

  const saveImage = async () => {
    const blob = await picture.current?.();
    if (!blob) return;
    const url = URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = "shellhub-device-map.png";
    link.click();
    URL.revokeObjectURL(url);
  };

  const located = modeTotal(locations, "all");
  const online = modeTotal(locations, "online");

  return (
    <div className="absolute inset-0 flex flex-col">
      <div className="px-8 pt-8 pb-1">
        <PageHeader
          icon={<MapIcon />}
          title="Where your devices are"
          description="Positions come from a GeoIP lookup of each device's IP address, accurate to the city at best."
        >
          <div className="flex items-center gap-2">
            <Choices<MapMode>
              choices={[
                { value: "all", label: "All", detail: compactCount(located) },
                {
                  value: "online",
                  label: "Online",
                  detail: compactCount(online),
                },
                {
                  value: "offline",
                  label: "Offline",
                  detail: compactCount(located - online),
                },
              ]}
              isPicked={(value) => value === mode}
              onPick={(value) => {
                setMode(value);
                pick(null);
              }}
            />
            <span aria-hidden="true" className="mx-1 h-6 w-px bg-border" />
            <button
              type="button"
              onClick={() => void saveImage()}
              aria-label="Save as image"
              title="Save as image"
              className="friendly-chip w-[2.4rem] justify-center !px-0"
            >
              <ArrowDownTrayIcon className="h-5 w-5" strokeWidth={2} />
            </button>
          </div>
        </PageHeader>

        <ApiErrorCallout error={error} />
      </div>

      <div className="friendly-map relative min-h-0 flex-1 overflow-hidden border-t border-border">
        <LocationsMap
          locations={locations}
          source={source}
          mode={mode}
          selected={area?.bounds}
          onSelect={pick}
          navigable
          pictureRef={picture}
          openPadding={OPEN_ON}
          areaPadding={CLEAR_OF_THE_LIST}
        />
        {!isLoading && !error && located === 0 && (
          <p className="absolute inset-x-0 top-8 z-10 text-center font-medium text-text-secondary">
            No device has a known place yet.
          </p>
        )}
        {area && (
          <DevicesHere
            key={area.bounds.join(",")}
            area={area}
            onClose={() => pick(null)}
          />
        )}
      </div>
    </div>
  );
}
