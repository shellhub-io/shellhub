import { CubeIcon, PlusIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { Link } from "react-router-dom";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import SearchField from "@/components/common/fields/SearchField";
import PageHeader from "@/components/common/PageHeader";
import PageLoader from "@/components/common/PageLoader";
import Pagination from "@/components/common/Pagination";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import DeviceTile from "@/components/friendly/DeviceTile";
import Face from "@/components/friendly/Face";
import ManageTagsModal from "@/components/ManageTagsModal";
import { usePagedList } from "@/hooks/usePagedList";
import AddDockerConnectorModal from "@/pages/containers/AddDockerConnectorModal";
import {
  CONTAINER_STATUS_TABS,
  CONTAINERS_CONSTRAINTS,
  CONTAINERS_DEFAULTS,
  containersQueryOptions,
  type ContainerListStatus,
  type ContainersParams,
} from "@/pages/containers/containersList";
import DeviceFilters from "@/pages/devices/DeviceFilters";
import { normalizeDeviceTags } from "@/utils/deviceTags";
import { tagFilterActions } from "@/utils/tagFilter";

const NOTHING: Record<ContainerListStatus, string> = {
  accepted: "There are no containers here yet.",
  pending: "No container is waiting for approval.",
  rejected: "No container was rejected.",
};

/**
 * The containers as tiles, by status, searched by name and filtered by tag. A container waiting
 * for a decision, or rejected, is decided on its own page. The URL carries the same parameters the
 * classic list uses.
 */
export default function Containers() {
  const {
    params,
    appliedSearch,
    setSearch,
    setFilter,
    mapArrayFilter,
    rows,
    isLoading,
    isPlaceholderData,
    error,
    refetch,
    pagination,
  } = usePagedList({
    defaults: CONTAINERS_DEFAULTS,
    constraints: CONTAINERS_CONSTRAINTS,
    query: (params: ContainersParams) => containersQueryOptions(params),
  });
  const [addOpen, setAddOpen] = useState(false);
  const [manageTagsOpen, setManageTagsOpen] = useState(false);
  const tagFilter = tagFilterActions((fn) => mapArrayFilter("tags", fn));
  const containers = rows.map(normalizeDeviceTags);
  const narrowed = appliedSearch !== "" || params.tags.length > 0;

  return (
    <div className="pb-8">
      <PageHeader
        icon={<CubeIcon />}
        title="Containers"
        description="The Docker containers connected through ShellHub Connector."
      >
        <button
          type="button"
          className="friendly-button"
          data-tone="go"
          onClick={() => setAddOpen(true)}
        >
          <PlusIcon className="h-5 w-5" strokeWidth={2} />
          Add Docker host
        </button>
      </PageHeader>

      <SegmentedTabs
        className="mt-6"
        tabs={CONTAINER_STATUS_TABS}
        value={params.status}
        onChange={(status) => setFilter("status", status)}
        label="Container status filter"
      />

      <div className="mb-5 mt-4 flex items-center gap-2">
        <SearchField
          full
          className="min-w-0 flex-1"
          value={params.search}
          onChange={setSearch}
          placeholder="Search by name"
          aria-label="Search containers by name"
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
        <PageLoader label="Loading containers" />
      ) : containers.length > 0 ? (
        <ul
          className={cn(
            "grid gap-3 sm:grid-cols-2 xl:grid-cols-3",
            isPlaceholderData && "opacity-60",
          )}
        >
          {containers.map((container) => (
            <DeviceTile
              key={container.uid}
              device={container}
              to={`/containers/${container.uid}`}
              action={
                params.status === "accepted" ? undefined : (
                  <Link
                    to={`/containers/${container.uid}`}
                    className="friendly-button"
                    data-tone="sheet"
                  >
                    Review
                  </Link>
                )
              }
            />
          ))}
        </ul>
      ) : (
        !error && (
          <div className="flex flex-col items-center py-16 text-center">
            <Face mood={narrowed ? "wait" : "sleep"} size={68} />
            <p className="mt-4 text-lg font-semibold text-text-primary">
              {narrowed
                ? "No container matches this search."
                : NOTHING[params.status]}
            </p>
          </div>
        )
      )}

      <Pagination {...pagination} itemLabel="container" />

      <ManageTagsModal
        open={manageTagsOpen}
        onClose={() => {
          setManageTagsOpen(false);
          void refetch();
        }}
        onTagRenamed={tagFilter.rename}
        onTagDeleted={tagFilter.remove}
      />
      <AddDockerConnectorModal
        open={addOpen}
        onClose={() => setAddOpen(false)}
      />
    </div>
  );
}
