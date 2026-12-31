import { CpuChipIcon, PlusIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { Link } from "react-router-dom";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import SearchField from "@/components/common/fields/SearchField";
import PageHeader from "@/components/common/PageHeader";
import PageLoader from "@/components/common/PageLoader";
import Pagination from "@/components/common/Pagination";
import RestrictedAction from "@/components/common/RestrictedAction";
import DeviceTile from "@/components/friendly/DeviceTile";
import Face from "@/components/friendly/Face";
import { useWaitingDevices } from "@/components/friendly/useWaitingDevices";
import WaitingCards from "@/components/friendly/WaitingCards";
import ManageTagsModal from "@/components/ManageTagsModal";
import { devicesQueryOptions } from "@/hooks/useDevices";
import { usePagedList } from "@/hooks/usePagedList";
import DeviceFilters from "@/pages/devices/DeviceFilters";
import { PER_PAGE } from "@/utils/pagination";
import { tagFilterActions } from "@/utils/tagFilter";

type DevicesParams = { page: number; search: string; tags: string[] };

const DEFAULTS: DevicesParams = { page: 1, search: "", tags: [] };

/**
 * The accepted devices as tiles, searched by name and filtered by tag, with the ones waiting for
 * approval on top. Its search, filter and page live in the URL under the names the classic list
 * uses, so a link to either opens both.
 */
export default function Devices() {
  const {
    params,
    appliedSearch,
    setSearch,
    mapArrayFilter,
    rows: devices,
    isLoading,
    isPlaceholderData,
    error,
    refetch,
    pagination,
  } = usePagedList({
    defaults: DEFAULTS,
    query: ({ page, search, tags }: DevicesParams) =>
      devicesQueryOptions({
        page,
        perPage: PER_PAGE,
        status: "accepted",
        search,
        filterTags: tags,
      }),
  });
  const waiting = useWaitingDevices();
  const [manageTagsOpen, setManageTagsOpen] = useState(false);
  const tagFilter = tagFilterActions((fn) => mapArrayFilter("tags", fn));
  const narrowed = appliedSearch !== "" || params.tags.length > 0;

  return (
    <div className="pb-8">
      <PageHeader
        icon={<CpuChipIcon />}
        title="Devices"
        description="Every device connected to this namespace."
      >
        <RestrictedAction permission="DeviceStatusUpdate">
          <Link
            to="/devices/add"
            className="friendly-button friendly-glow"
            data-tone="go"
          >
            <PlusIcon className="h-5 w-5" strokeWidth={2} />
            Add device
          </Link>
        </RestrictedAction>
      </PageHeader>

      <WaitingCards waiting={waiting} />

      <div className="mb-5 mt-6 flex items-center gap-2">
        <SearchField
          full
          toolbar
          className="min-w-0 flex-1"
          value={params.search}
          onChange={setSearch}
          placeholder="Search by name"
          aria-label="Search devices by name"
        />
        <DeviceFilters
          filterTags={params.tags}
          onAdd={tagFilter.add}
          onRemove={tagFilter.remove}
          onClearAll={tagFilter.clear}
          onManageTags={() => setManageTagsOpen(true)}
        />
      </div>

      <ApiErrorCallout error={error} />

      {isLoading ? (
        <PageLoader label="Loading devices" />
      ) : devices.length > 0 ? (
        <ul
          className={cn(
            "grid gap-3 sm:grid-cols-2 xl:grid-cols-3",
            isPlaceholderData && "opacity-60",
          )}
        >
          {devices.map((device) => (
            <DeviceTile key={device.uid} device={device} />
          ))}
        </ul>
      ) : (
        !error && (
          <div className="flex flex-col items-center py-16 text-center">
            <Face mood={narrowed ? "wait" : "sleep"} size={68} />
            <p className="mt-4 text-lg font-semibold text-text-primary">
              {narrowed
                ? "No device matches this search."
                : "There are no devices here yet."}
            </p>
            {narrowed && (
              <button
                type="button"
                className="friendly-link mt-1"
                onClick={() => {
                  setSearch("");
                  tagFilter.clear();
                }}
              >
                Show all devices
              </button>
            )}
          </div>
        )
      )}

      <Pagination {...pagination} itemLabel="device" />

      <ManageTagsModal
        open={manageTagsOpen}
        onClose={() => {
          setManageTagsOpen(false);
          void refetch();
        }}
        onTagRenamed={tagFilter.rename}
        onTagDeleted={tagFilter.remove}
      />
    </div>
  );
}
