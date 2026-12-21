import {
  ArrowLeftIcon,
  ChevronUpIcon,
  MapIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { IconButton, Spinner } from "@shellhub/design-system/primitives";
import { useQuery } from "@tanstack/react-query";
import { useId, useState, type CSSProperties } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { paginatedQueryOptions } from "@/api/pagination";
import { getDevices, getDevicesQueryKey } from "@/client";
import RadioGroupField from "@/components/common/fields/RadioGroupField";
import RadioSegment from "@/components/common/fields/RadioSegment";
import { useDeviceLocations } from "@/hooks/useDeviceRequests";
import AreaDevicesPanel from "./AreaDevicesPanel";
import LocationsMap from "./LocationsMap";
import {
  areaPadding,
  areaWithin,
  compactCount,
  formatBounds,
  modeTotal,
  ONLINE_COLOR_STOPS,
  parseBounds,
  type MapMode,
} from "./mapModel";

const [[OFFLINE_SHARE], [PARTIAL_SHARE], [ONLINE_SHARE]] = ONLINE_COLOR_STOPS;
const PARTIAL_AT =
  ((PARTIAL_SHARE - OFFLINE_SHARE) / (ONLINE_SHARE - OFFLINE_SHARE)) * 100;

function percent(share: number): string {
  return `${Math.round(share * 100)}%`;
}

const SUMMARY_FOLDED_KEY = "shellhub:deviceMap:summaryFolded";

function readSummaryFolded(): boolean {
  try {
    return localStorage.getItem(SUMMARY_FOLDED_KEY) === "true";
  } catch {
    return false;
  }
}

function storeSummaryFolded(folded: boolean) {
  try {
    if (folded) localStorage.setItem(SUMMARY_FOLDED_KEY, "true");
    else localStorage.removeItem(SUMMARY_FOLDED_KEY);
  } catch {
    return;
  }
}

const MODES: { value: MapMode; label: string }[] = [
  { value: "all", label: "All" },
  { value: "online", label: "Online" },
  { value: "offline", label: "Offline" },
];

function Stat({
  label,
  value,
  accent,
}: {
  label: string;
  value: string;
  accent?: string;
}) {
  const labelId = useId();
  return (
    // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- this groups related content, not form controls, so a <fieldset> does not fit
    <div role="group" aria-labelledby={labelId}>
      <p
        id={labelId}
        className="text-3xs font-mono font-semibold uppercase tracking-label text-text-muted"
      >
        {label}
      </p>
      <p
        className={cn(
          "mt-0.5 font-mono text-lg font-semibold tabular-nums text-text-primary",
          accent,
        )}
      >
        {value}
      </p>
    </div>
  );
}

/**
 * The device map: every accepted device with a known position, clustered on a world map and
 * refreshed every thirty seconds. Picking a cluster or point lists the devices in it, or opens the
 * brief of a point's one device. The area picked lives in the URL as ?area=west,south,east,north,
 * so a link or a reload opens the map on it once a read of the locations has succeeded; a value
 * that does not parse is ignored. The devices with no position are counted against the device
 * list, which leaves connector containers out as the map does. The summary card folds to its
 * Dashboard link, title row, online count, mode switch and any load error or no-position notice,
 * and stays folded across reloads where the browser lets the page store it. The area panel folds
 * to its header and stays folded across the areas picked. A cluster picked is framed clear of the
 * panels as they are folded at that moment; a point picked leaves the view where it is.
 */
export default function DeviceMap() {
  const [mode, setMode] = useState<MapMode>("all");
  const [summaryFolded, setSummaryFolded] = useState(readSummaryFolded);
  const [areaFolded, setAreaFolded] = useState(false);
  const summaryId = useId();
  const modesLabelId = useId();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();

  const { locations, source, isLoading, read, error } = useDeviceLocations();
  const picked = parseBounds(searchParams.get("area"));
  const area = picked && read ? areaWithin(locations, picked) : null;
  const { data: listed } = useQuery(
    paginatedQueryOptions(getDevices, getDevicesQueryKey, {
      query: { status: "accepted", page: 1, per_page: 1 },
    }),
  );

  const located = modeTotal(locations, "all");
  const online = modeTotal(locations, "online");
  const unlocated = Math.max(0, (listed?.totalCount ?? located) - located);

  return (
    <div className="absolute inset-0 overflow-hidden bg-background">
      <LocationsMap
        locations={locations}
        source={source}
        mode={mode}
        selected={area?.bounds}
        onSelect={(selected) => {
          if (!selected && !searchParams.has("area")) return;
          void navigate(
            {
              search: selected ? `?area=${formatBounds(selected.bounds)}` : "",
            },
            { replace: true },
          );
        }}
        navigable
        areaPadding={areaPadding({ summary: summaryFolded, area: areaFolded })}
      />

      <section className="absolute left-4 top-4 z-10 w-72 rounded-xl border border-border bg-surface/95 p-4 shadow-float backdrop-blur">
        <div className="mb-3 flex items-center justify-between">
          <Link
            to="/dashboard"
            className="inline-flex items-center gap-1 text-2xs font-mono font-semibold uppercase tracking-label text-text-muted transition-colors hover:text-primary"
          >
            <ArrowLeftIcon className="h-3 w-3" />
            Dashboard
          </Link>
          <IconButton
            aria-label="Map details"
            aria-expanded={!summaryFolded}
            aria-controls={summaryId}
            variant="ghost"
            size="sm"
            className="-my-1.5 -mr-1.5"
            onClick={() => {
              storeSummaryFolded(!summaryFolded);
              setSummaryFolded(!summaryFolded);
            }}
          >
            <ChevronUpIcon
              className={cn(
                "h-4 w-4 transition-transform",
                summaryFolded && "rotate-180",
              )}
            />
          </IconButton>
        </div>
        <div className="flex items-center gap-2">
          <MapIcon className="h-5 w-5 shrink-0 text-primary" />
          <h1 className="text-sm font-semibold text-text-primary">
            Device Map
          </h1>
          {summaryFolded && (
            <span className="truncate font-mono text-2xs text-text-secondary">
              <span className="text-accent-green">{compactCount(online)}</span>
              {`/${compactCount(located)} online`}
            </span>
          )}
          {isLoading && <Spinner size="sm" className="ml-auto" />}
        </div>

        <div id={summaryId} hidden={summaryFolded}>
          <p className="mt-3 text-2xs leading-relaxed text-text-muted">
            Positions come from a GeoIP lookup of the address each device
            connects from, so they are accurate to the city at best.
          </p>

          <div className="mt-4 grid grid-cols-3 gap-3">
            <Stat label="Located" value={compactCount(located)} />
            <Stat
              label="Online"
              value={compactCount(online)}
              accent="text-accent-green"
            />
            <Stat
              label="No position"
              value={compactCount(unlocated)}
              accent="text-text-secondary"
            />
          </div>

          {mode === "all" && (
            <div className="mt-4">
              <div
                className="h-1.5 rounded-full bg-gradient-to-r from-accent-red via-accent-yellow to-accent-green"
                style={
                  {
                    "--tw-gradient-via-position": `${PARTIAL_AT}%`,
                  } as CSSProperties
                }
              />
              <div className="relative mt-1 h-3 font-mono text-3xs text-text-muted">
                <span className="absolute left-0">
                  ≤{percent(OFFLINE_SHARE)} online
                </span>
                <span
                  className="absolute -translate-x-1/2"
                  style={{ left: `${PARTIAL_AT}%` }}
                >
                  {percent(PARTIAL_SHARE)}
                </span>
                <span className="absolute right-0">
                  {percent(ONLINE_SHARE)}
                </span>
              </div>
            </div>
          )}
        </div>

        {error && (
          <p className="mt-3 text-xs text-accent-red">
            Could not load device locations.
          </p>
        )}
        {!isLoading && !error && locations.length === 0 && (
          <p className="mt-3 text-xs text-text-secondary">
            No accepted device has a known position yet.
          </p>
        )}
        <span id={modesLabelId} className="sr-only">
          Devices shown
        </span>
        <RadioGroupField
          labelledBy={modesLabelId}
          value={mode}
          onChange={setMode}
          containerClassName="mt-3 flex gap-1 rounded-lg border border-border bg-background/60 p-0.5"
        >
          {MODES.map((option) => (
            <RadioSegment
              key={option.value}
              value={option.value}
              label={option.label}
            />
          ))}
        </RadioGroupField>
      </section>

      {area && (
        <AreaDevicesPanel
          key={area.bounds.join(",")}
          area={area}
          folded={areaFolded}
          onToggleFold={() => setAreaFolded(!areaFolded)}
          onClose={() => {
            void navigate({ search: "" }, { replace: true });
          }}
        />
      )}
    </div>
  );
}
