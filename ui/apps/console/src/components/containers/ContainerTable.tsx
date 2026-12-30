import {
  ExclamationTriangleIcon,
  ServerStackIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useState } from "react";
import { Link } from "react-router-dom";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  listContainers,
  listContainersQueryKey,
  type Container,
} from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyCell from "@/components/common/EmptyCell";
import PickFilter from "@/components/common/fields/PickFilter";
import SearchField from "@/components/common/fields/SearchField";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import { PolicyChip } from "@/components/policies/PolicyChips";
import { CHIP_ICON } from "@/components/policies/policyStyles";
import {
  CONTAINERS_REFRESH_MS,
  useContainerHosts,
} from "@/hooks/useContainerRequests";
import { usePagedList } from "@/hooks/usePagedList";
import { useTerminalStore } from "@/stores/terminalStore";
import { PER_PAGE } from "@/utils/pagination";
import ContainerActions from "./ContainerActions";
import { containerState } from "./containerState";
import RegisterBrowser from "./RegisterBrowser";

const STATES = ["", "running", "stopped"] as const;

type ListParams = {
  page: number;
  search: string;
  state: (typeof STATES)[number];
  host: string;
};

const DEFAULTS: ListParams = { page: 1, search: "", state: "", host: "" };

/**
 * The namespace's containers, with search and filters kept in the URL and what the person may do with
 * each. deviceUid narrows it to one device and leaves out the host column and filter.
 */
export default function ContainerTable({ deviceUid }: { deviceUid?: string }) {
  const enterContainer = useTerminalStore((s) => s.enterContainer);
  const [registering, setRegistering] = useState(false);
  const hosts = useContainerHosts({ enabled: !deviceUid });
  const {
    rows,
    isLoading,
    isPlaceholderData,
    error,
    pagination,
    params,
    setSearch,
    setFilter,
  } = usePagedList({
    defaults: DEFAULTS,
    constraints: { state: STATES },
    query: ({ page, search, state, host }: ListParams) => ({
      ...paginatedQueryOptions(listContainers, listContainersQueryKey, {
        query: {
          page,
          per_page: PER_PAGE,
          ...(search && { search }),
          ...(state && { state }),
          ...((deviceUid ?? host) && { device_uid: deviceUid ?? host }),
        },
      }),
      retry: false,
      refetchInterval: CONTAINERS_REFRESH_MS,
    }),
  });

  const enter = (c: Container, logs: boolean) =>
    enterContainer(
      { uid: c.device_uid, name: c.device_name },
      { id: c.id, name: c.name, logs },
    );

  const hostOptions = (hosts.data ?? []).map((host) => ({
    value: host.device_uid,
    label: host.device_name,
  }));
  const filtered = !!(params.search || params.state || params.host);

  const columns: Column<Container>[] = [
    {
      key: "name",
      header: "Container",
      render: (c) => (
        <span className="flex items-center gap-3">
          <span
            className={cn(
              "w-2 h-2 rounded-full shrink-0",
              c.state === "running" && c.device_online
                ? "bg-accent-green"
                : "bg-border-light",
            )}
          />
          <span className="min-w-0">
            <span className="block text-sm font-medium text-text-primary break-all">
              {c.name}
            </span>
            <span className="block text-2xs font-mono text-text-muted break-all">
              {c.image}
            </span>
          </span>
        </span>
      ),
    },
    {
      key: "project",
      header: "Project",
      render: (c) =>
        c.project ? (
          <span className="text-sm text-text-secondary">{c.project}</span>
        ) : (
          <EmptyCell />
        ),
    },
    ...(deviceUid
      ? []
      : [
          {
            key: "host",
            header: "Host",
            render: (c: Container) => (
              <Link
                to={`/devices/${c.device_uid}?tab=containers`}
                className="text-sm text-text-secondary hover:text-primary hover:underline"
              >
                {c.device_name}
              </Link>
            ),
          },
        ]),
    {
      key: "state",
      header: "State",
      render: (c) => (
        <span className="flex flex-wrap items-center gap-1.5 text-xs text-text-muted">
          {c.device_online ? containerState(c) : `Host offline, was ${c.state}`}
          {c.host_hold && (
            <PolicyChip
              tone="yellow"
              title={`It has ${c.host_hold}, so running a command in it amounts to root on the device and needs host access.`}
              icon={
                <ExclamationTriangleIcon
                  className={CHIP_ICON}
                  strokeWidth={2}
                />
              }
            >
              Reaches the host
            </PolicyChip>
          )}
        </span>
      ),
    },
    {
      key: "actions",
      header: "",
      render: (c) => (
        <ContainerActions
          container={c}
          onFollow={() => enter(c, true)}
          onEnter={() => enter(c, false)}
          onUnregistered={() => setRegistering(true)}
        />
      ),
    },
  ];

  return (
    <>
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <SearchField
            value={params.search}
            onChange={setSearch}
            toolbar
            placeholder="Search by name, image or project…"
            aria-label="Search containers"
          />
          {!deviceUid && (
            <PickFilter
              icon={<ServerStackIcon strokeWidth={2} />}
              label="Host"
              anyLabel="Any host"
              value={params.host}
              selectedLabel={
                hostOptions.find((o) => o.value === params.host)?.label ??
                params.host.slice(0, 12)
              }
              options={hostOptions}
              onChange={(host) => setFilter("host", host)}
            />
          )}
        </div>
        <SegmentedTabs
          label="State"
          value={params.state}
          onChange={(state) => setFilter("state", state)}
          tabs={[
            { label: "All", value: "" },
            { label: "Running", value: "running" },
            { label: "Stopped", value: "stopped" },
          ]}
        />
      </div>

      <ApiErrorCallout error={error} />

      <DataTable
        label="Containers"
        columns={columns}
        data={rows}
        rowKey={(c) => `${c.device_uid} ${c.id}`}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage="Loading containers..."
        {...pagination}
        itemLabel="container"
        emptyMessage={
          filtered ? "No container matches these filters" : "No containers here"
        }
      />

      {registering && <RegisterBrowser onClose={() => setRegistering(false)} />}
    </>
  );
}
