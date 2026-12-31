import {
  CpuChipIcon,
  PencilSquareIcon,
  PlusIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { useState } from "react";
import { Link } from "react-router-dom";
import ActionDialog from "@/components/common/ActionDialog";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import { type Column } from "@/components/common/DataTable";
import SearchField from "@/components/common/fields/SearchField";
import PageHeader from "@/components/common/PageHeader";
import PageLoader from "@/components/common/PageLoader";
import Pagination from "@/components/common/Pagination";
import RestrictedAction from "@/components/common/RestrictedAction";
import Face from "@/components/friendly/Face";
import RowActions from "@/components/friendly/RowActions";
import { useWaitingCount } from "@/components/friendly/useWaitingDevices";
import WaitingCard from "@/components/friendly/WaitingCard";
import { presence } from "@/components/friendly/words";
import ManageTagsModal from "@/components/ManageTagsModal";
import { useActionDialog } from "@/hooks/useActionDialog";
import { useDeviceActionRunner } from "@/hooks/useDeviceActionRunner";
import { devicesQueryOptions, type NormalizedDevice } from "@/hooks/useDevices";
import { usePagedList } from "@/hooks/usePagedList";
import { useTableSort } from "@/hooks/useTableSort";
import DeviceFilters from "@/pages/devices/DeviceFilters";
import { useTerminalStore } from "@/stores/terminalStore";
import { tagFilterActions } from "@/utils/tagFilter";
import DeviceTable, { type Picked } from "./DeviceTable";
import EditDeviceDialog from "./EditDeviceDialog";
import { RemoveManyDialog, TagManyDialog } from "./ManyDevicesDialogs";

const DEVICES_PER_PAGE = 100;

type DevicesParams = { page: number; search: string; tags: string[] };

type DeviceSort = "name" | "last_seen";

const MAC = /^([\da-f]{2}:){5}[\da-f]{2}$/i;

function inLowerCase(mac = ""): string {
  return MAC.test(mac) ? mac.toLowerCase() : mac;
}

const COLUMNS: Column<NormalizedDevice>[] = [
  {
    key: "last_seen",
    header: "Status",
    sortable: true,
    render: (device) => (
      <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-text-secondary">
        <span
          className="friendly-dot"
          data-state={device.online ? "on" : "off"}
        />
        {presence(device)}
      </span>
    ),
  },
  {
    key: "ip",
    header: "IP address",
    render: ({ remote_addr, identity }) => (
      <div className="grid justify-items-start gap-0.5 whitespace-nowrap">
        <code className="font-mono text-[0.8125rem] leading-5 text-text-secondary">
          {remote_addr || "Unknown"}
        </code>
        <code className="font-mono text-[0.75rem] leading-5 text-text-muted">
          {inLowerCase(identity?.mac)}
        </code>
      </div>
    ),
  },
];

const DEFAULTS: DevicesParams = { page: 1, search: "", tags: [] };

/**
 * The accepted devices as a table, searched by name and filtered by tag, with the ones waiting for
 * approval on top, and picked to be tagged or removed together. Its search, filter and page live in the URL under the names the classic list
 * uses, so a link to either opens both.
 */
export default function Devices() {
  const { sortBy, orderBy, handleSort } = useTableSort<DeviceSort>({
    defaultField: "last_seen",
    onSortChange: () => setPage(1),
  });
  const {
    params,
    setPage,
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
    perPage: DEVICES_PER_PAGE,
    query: ({ page, search, tags }: DevicesParams) =>
      devicesQueryOptions({
        page,
        perPage: DEVICES_PER_PAGE,
        status: "accepted",
        search,
        filterTags: tags,
        sortBy,
        orderBy,
      }),
  });
  const waiting = useWaitingCount();
  const connect = useTerminalStore((s) => s.connect);
  const [picked, setPicked] = useState<Picked>(new Map());
  const [bulk, setBulk] = useState<"tag" | "remove" | null>(null);
  const [editing, setEditing] = useState<NormalizedDevice | null>(null);
  const runAction = useDeviceActionRunner();
  const dialog = useActionDialog({
    onSuccess: () => {
      const uid = dialog.action?.entity.uid;
      setPicked(new Map([...picked].filter(([id]) => id !== uid)));
    },
  });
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

      <WaitingCard count={waiting} />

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
        <DeviceTable
          label="Devices"
          devices={devices}
          picked={picked}
          onPick={setPicked}
          pickedActions={
            <>
              <RestrictedAction permission="TagCreate">
                <button
                  type="button"
                  className="friendly-button"
                  onClick={() => setBulk("tag")}
                >
                  Add tags
                </button>
              </RestrictedAction>
              <RestrictedAction permission="DeviceRemove">
                <button
                  type="button"
                  className="friendly-button"
                  data-tone="bad"
                  onClick={() => setBulk("remove")}
                >
                  Remove
                </button>
              </RestrictedAction>
            </>
          }
          columns={COLUMNS}
          actions={(device) => (
            <>
              <div className="friendly-actions friendly-on-hover flex items-center">
                <RowActions
                  actions={[
                    {
                      label: "Edit",
                      name: device.name,
                      icon: <PencilSquareIcon />,
                      onSelect: () => setEditing(device),
                      permission: "DeviceUpdate",
                    },
                    {
                      label: "Remove",
                      name: device.name,
                      icon: <TrashIcon />,
                      onSelect: () => dialog.requestAction(device, "remove"),
                      permission: "DeviceRemove",
                      danger: true,
                    },
                  ]}
                />
              </div>
              {device.online && (
                <RestrictedAction permission="DeviceConnect">
                  <button
                    type="button"
                    className="friendly-button"
                    aria-label={`Connect to ${device.name}`}
                    onClick={() => connect(device.uid, device.name)}
                  >
                    Connect
                  </button>
                </RestrictedAction>
              )}
            </>
          )}
          sort={{
            sortField: sortBy,
            sortOrder: orderBy,
            onSort: handleSort,
          }}
          isPlaceholderData={isPlaceholderData}
        />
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

      {editing && (
        <EditDeviceDialog device={editing} onClose={() => setEditing(null)} />
      )}
      {bulk === "tag" && (
        <TagManyDialog
          devices={[...picked.values()]}
          onClose={() => setBulk(null)}
          onDone={setPicked}
        />
      )}
      {bulk === "remove" && (
        <RemoveManyDialog
          devices={[...picked.values()]}
          onClose={() => setBulk(null)}
          onDone={setPicked}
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
