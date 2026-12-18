import { useState } from "react";
import { useNavigate, Link } from "react-router-dom";
import {
  devicesQueryOptions,
  MAX_VALUE_FILTERS,
  type NormalizedDevice,
} from "@/hooks/useDevices";
import { useTableSort } from "@/hooks/useTableSort";
import { usePagedList } from "@/hooks/usePagedList";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useFirstRunEligible } from "@/hooks/useFirstRunEligible";
import { useTerminalStore } from "@/stores/terminalStore";
import PageHeader from "@/components/common/PageHeader";
import ManageTagsModal from "@/components/ManageTagsModal";
import CopyButton from "@/components/common/CopyButton";
import OfflineLabel from "@/components/common/OfflineLabel";
import PlatformBadge from "@/components/common/PlatformBadge";
import OnlineDot from "@/components/common/OnlineDot";
import LastSeenCell from "@/components/common/LastSeenCell";
import DataTable, { type Column } from "@/components/common/DataTable";
import SearchField from "@/components/common/fields/SearchField";
import { buildSshid } from "@/utils/sshid";
import TagsPopover from "@/components/common/TagsPopover";
import {
  useAddDeviceTag,
  useRemoveDeviceTag,
  useRenameDevice,
} from "@/hooks/useDeviceRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import {
  CheckIcon,
  PlusIcon,
  XMarkIcon,
  CpuChipIcon,
  ChevronDoubleRightIcon,
  TagIcon,
} from "@heroicons/react/24/outline";
import { Button, IconButton } from "@shellhub/design-system/primitives";
import RestrictedAction from "@/components/common/RestrictedAction";
import RenameableName from "@/components/common/RenameableName";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import { PER_PAGE } from "@/utils/pagination";
import { tagField } from "@/utils/deviceTags";
import {
  isSystemTag,
  systemTagValue,
  tagDisplayName,
} from "@/utils/systemTags";
import { useSystemTagLabels } from "@/hooks/useSystemTagLabels";
import { optionalColumn, useDeviceColumns } from "@/stores/deviceColumnsStore";
import { tagFilterActions } from "@/utils/tagFilter";
import { useNavSectionTitle } from "@/components/layout/navSections";
import WaitingForApproval from "./WaitingForApproval";
import DeviceFilters from "./DeviceFilters";
import DeviceColumns from "./DeviceColumns";
import { TOOLBAR_CONTROL } from "./toolbar";
import { useShownTagColumns } from "./useShownTagColumns";
import { useValueFilters, valueFiltersOf } from "./useValueFilters";

type DevicesParams = {
  page: number;
  search: string;
  tags: string[];
  values: string[];
};

const DEFAULTS: DevicesParams = {
  page: 1,
  search: "",
  tags: [],
  values: [],
};

type SortField = "name" | "last_seen" | ReturnType<typeof tagField>;

function FilterableValue({
  tag,
  value,
  label,
  filterLabel,
  onFilter,
}: {
  tag: string;
  value: string;
  label: string;
  filterLabel: string;
  onFilter: (tag: string, value: string) => void;
}) {
  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onFilter(tag, value);
      }}
      title={`Filter by ${tagDisplayName(tag)} = ${filterLabel}`}
      className="text-xs text-text-primary truncate max-w-[180px] hover:text-primary hover:underline transition-colors"
    >
      {label}
    </button>
  );
}

function TagValueCell({
  device,
  tag,
  onFilter,
  systemTagLabel,
}: {
  device: NormalizedDevice;
  tag: string;
  onFilter: (tag: string, value: string) => void;
  systemTagLabel: (tag: string, value: string) => string;
}) {
  const value = isSystemTag(tag)
    ? systemTagValue(device, tag)
    : Object.hasOwn(device.tagValues, tag)
      ? device.tagValues[tag]
      : undefined;
  if (value !== undefined) {
    const filterLabel = systemTagLabel(tag, value);
    const label =
      tag === "shellhub.io/os"
        ? device.info?.pretty_name || value
        : filterLabel;
    return (
      <FilterableValue
        tag={tag}
        value={value}
        label={label}
        filterLabel={filterLabel}
        onFilter={onFilter}
      />
    );
  }
  if (device.tags.includes(tag)) {
    return (
      <span role="img" aria-label={`Has ${tag}`} title={`Has ${tag}`}>
        <CheckIcon
          className="w-3.5 h-3.5 text-accent-green"
          strokeWidth={2.5}
        />
      </span>
    );
  }
  return <span className="text-xs text-text-muted/40">—</span>;
}

/**
 * The devices list — the console's main page — filtered by status, search and tags, with the
 * filter state held in the URL so a view can be shared.
 */
export default function Devices() {
  const sectionTitle = useNavSectionTitle("/devices");
  const { sortBy, orderBy, handleSort, renameField } = useTableSort<SortField>({
    defaultField: "last_seen",
    onSortChange: () => setPage(1),
  });
  const {
    params,
    appliedSearch: searchTerm,
    setPage,
    setSearch,
    setFilters,
    mapArrayFilter,
    rows: devices,
    isLoading,
    isPlaceholderData,
    error,
    refetch,
    pagination,
  } = usePagedList({
    defaults: DEFAULTS,
    query: ({ page, search, tags, values }: DevicesParams) =>
      devicesQueryOptions({
        page,
        perPage: PER_PAGE,
        status: "accepted",
        search,
        filterTags: tags,
        filterValues: valueFiltersOf(values),
        sortBy,
        orderBy,
      }),
  });

  const firstRunOpen =
    useFirstRunEligible() === true &&
    !searchTerm &&
    params.tags.length === 0 &&
    params.values.length === 0;

  const addDeviceTag = useAddDeviceTag();
  const removeDeviceTag = useRemoveDeviceTag();
  const renameDevice = useRenameDevice();
  const canRename = useHasPermission("DeviceUpdate");
  const [manageTagsOpen, setManageTagsOpen] = useState(false);

  const { namespace: currentNamespace } = useCurrentNamespace();
  const navigate = useNavigate();

  const nsName = currentNamespace?.name ?? "";

  const tagFilter = tagFilterActions((fn) => mapArrayFilter("tags", fn));

  const {
    valueFilters,
    limitHit: valueLimitHit,
    add: addValueFilter,
    remove: removeValueFilter,
    renameTag: renameTagInFilters,
    removeTag: removeTagFromFilters,
    clear: clearFilters,
  } = useValueFilters(params, setFilters);

  const {
    rename: renameTagColumn,
    shown: shownTagColumns,
    show: showTagColumn,
    hide: hideTagColumn,
  } = useShownTagColumns(sortBy, () => handleSort("last_seen"));
  const { hiddenBuiltins, toggleBuiltin } = useDeviceColumns();
  const systemTagLabel = useSystemTagLabels([
    ...shownTagColumns,
    ...valueFilters.map((f) => f.name),
  ]);

  const columns = ((): Column<NormalizedDevice>[] => {
    const [hostnameColumn, ...detailColumns]: Column<NormalizedDevice>[] = [
      {
        key: "name",
        header: "Hostname",
        stickyLeft: "3rem",
        sortable: true,
        render: (device) => (
          <RenameableName
            uid={device.uid}
            name={device.name}
            entityLabel="device"
            rename={renameDevice.mutateAsync}
            canRename={canRename}
            nsName={nsName}
          />
        ),
      },
      {
        ...optionalColumn("os"),
        render: (device) => (
          <div className="flex items-center gap-2">
            <span className="text-xs text-text-secondary truncate max-w-[160px]">
              {device.info?.pretty_name ?? "Unknown"}
            </span>
            {device.info?.platform && (
              <PlatformBadge platform={device.info.platform} />
            )}
          </div>
        ),
      },
      {
        ...optionalColumn("tags"),
        render: (device) => (
          <TagsPopover
            uid={device.uid}
            tags={device.tags}
            values={device.tagValues}
            addTag={addDeviceTag.mutateAsync}
            removeTag={removeDeviceTag.mutateAsync}
            onFilterTag={tagFilter.add}
            onFilterValue={addValueFilter}
          />
        ),
      },
      ...shownTagColumns.map((tag): Column<NormalizedDevice> => ({
        key: tagField(tag),
        header: tagDisplayName(tag),
        headerTitle: tag,
        sortable: true,
        headerAction: (
          <button
            type="button"
            aria-label={`Hide the ${tagDisplayName(tag)} column`}
            title={`Hide the ${tagDisplayName(tag)} column`}
            onClick={() => hideTagColumn(tag)}
            className="-my-1 p-0.5 rounded-sm text-text-muted hover:text-text-primary transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary/50"
          >
            <XMarkIcon className="w-3 h-3" strokeWidth={2.5} />
          </button>
        ),
        render: (device) => (
          <TagValueCell
            device={device}
            tag={tag}
            onFilter={addValueFilter}
            systemTagLabel={systemTagLabel}
          />
        ),
      })),
      {
        ...optionalColumn("last_seen"),
        sortable: true,
        render: (device) => <LastSeenCell value={device.last_seen} />,
      },
    ];

    const all: Column<NormalizedDevice>[] = [
      {
        key: "online",
        header: "",
        stickyLeft: "0",
        headerClassName: "w-12 min-w-[3rem] max-w-[3rem]",
        render: (device) => <OnlineDot online={device.online} />,
      },
      hostnameColumn,
      {
        ...optionalColumn("sshid"),
        render: (device) => {
          const sshid = nsName
            ? buildSshid(nsName, device.name)
            : device.uid.substring(0, 8);
          return (
            <div className="flex items-center gap-1">
              <code
                className="text-2xs font-mono text-text-muted truncate max-w-[220px]"
                title={sshid}
              >
                {sshid}
              </code>
              <CopyButton text={sshid} />
            </div>
          );
        },
      },
      ...detailColumns,
      {
        key: "connect",
        header: "",
        headerClassName: "w-20",
        render: (device) =>
          device.online ? (
            <RestrictedAction permission="DeviceConnect">
              <Button
                variant="successSoft"
                size="sm"
                icon={
                  <ChevronDoubleRightIcon className="w-3 h-3" strokeWidth={2} />
                }
                onClick={(e) => {
                  e.stopPropagation();
                  useTerminalStore.getState().connect(device.uid, device.name);
                }}
              >
                Connect
              </Button>
            </RestrictedAction>
          ) : (
            <OfflineLabel />
          ),
      },
    ];

    return all.filter(
      (column) => !hiddenBuiltins.some((key) => key === column.key),
    );
  })();

  return (
    <div>
      <PageHeader
        icon={<CpuChipIcon className="w-6 h-6" />}
        overline={sectionTitle}
        title="Devices"
        description="Manage and monitor all devices connected to your namespace"
      />

      <div className="flex flex-col sm:flex-row sm:items-center gap-2 mb-5 animate-fade-in">
        <SearchField
          full
          toolbar
          className="flex-1 min-w-0"
          value={params.search}
          onChange={(next) => setSearch(next)}
          placeholder="Search by hostname or tag value..."
          aria-label="Search devices by hostname or tag value"
        />

        <div className="flex items-center gap-2">
          <DeviceFilters
            filterTags={params.tags}
            onAdd={tagFilter.add}
            onRemove={tagFilter.remove}
            onClearAll={tagFilter.clear}
          />

          <DeviceColumns
            shown={shownTagColumns}
            onShow={showTagColumn}
            onHide={hideTagColumn}
            hiddenBuiltins={hiddenBuiltins}
            onToggleBuiltin={toggleBuiltin}
          />

          <button
            type="button"
            onClick={() => setManageTagsOpen(true)}
            className={TOOLBAR_CONTROL}
          >
            <TagIcon className="w-3.5 h-3.5" strokeWidth={2} />
            Manage tags
          </button>

          <WaitingForApproval />

          <RestrictedAction permission="DeviceStatusUpdate">
            <Button
              as={Link}
              to="/devices/add"
              size="sm"
              className="h-9"
              icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
            >
              Add Device
            </Button>
          </RestrictedAction>
        </div>
      </div>

      {(params.tags.length > 0 || valueFilters.length > 0) && (
        <div className="flex items-center gap-1.5 flex-wrap -mt-2 mb-4 animate-fade-in">
          {params.tags.map((tag) => (
            <span
              key={tag}
              className="inline-flex items-center gap-1.5 h-7 pl-2.5 pr-1 text-xs rounded-md border border-primary/25 bg-primary/10 text-primary"
            >
              <span className="text-text-secondary">Tag:</span>
              {tag}
              <IconButton
                size="sm"
                aria-label={`Remove the ${tag} filter`}
                onClick={() => tagFilter.remove(tag)}
              >
                <XMarkIcon className="w-3 h-3" strokeWidth={2.5} />
              </IconButton>
            </span>
          ))}
          {valueFilters.map(({ name, value }) => (
            <span
              key={name}
              title={`${name} = ${value}`}
              className="inline-flex items-center gap-1.5 h-7 pl-2.5 pr-1 text-xs rounded-md border border-primary/25 bg-primary/10 text-primary"
            >
              <span className="text-text-secondary">
                {tagDisplayName(name)} =
              </span>
              {systemTagLabel(name, value)}
              <IconButton
                size="sm"
                aria-label={`Remove the ${tagDisplayName(name)} = ${systemTagLabel(name, value)} filter`}
                onClick={() => removeValueFilter(name)}
              >
                <XMarkIcon className="w-3 h-3" strokeWidth={2.5} />
              </IconButton>
            </span>
          ))}
          {valueLimitHit && (
            <span className="text-2xs text-text-muted">
              Up to {MAX_VALUE_FILTERS} value filters
            </span>
          )}
          <Button variant="ghost" size="sm" onClick={clearFilters}>
            Clear all
          </Button>
        </div>
      )}

      <ApiErrorCallout error={error} />

      <DataTable
        columns={columns}
        data={devices}
        rowKey={(device) => device.uid}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage="Loading devices..."
        {...pagination}
        itemLabel="device"
        singleLineCells
        onRowClick={(device) => void navigate(`/devices/${device.uid}`)}
        sortField={sortBy}
        sortOrder={orderBy}
        onSort={handleSort}
        emptyState={
          <div className="text-center">
            <CpuChipIcon
              className="w-10 h-10 text-text-muted/30 mx-auto mb-3"
              strokeWidth={1}
            />
            <p className="text-xs font-mono text-text-muted">
              {searchTerm
                ? `No devices matching "${searchTerm}"`
                : "No devices found"}
            </p>
            {firstRunOpen && (
              <Link
                to="/dashboard"
                className="inline-block mt-3 text-xs font-medium text-primary hover:text-primary-400 transition-colors"
              >
                Continue setup
              </Link>
            )}
          </div>
        }
      />

      <ManageTagsModal
        open={manageTagsOpen}
        onClose={() => {
          setManageTagsOpen(false);
          void refetch();
        }}
        onTagRenamed={(oldName, newName) => {
          renameField(tagField(oldName), tagField(newName));
          renameTagColumn(oldName, newName);
          renameTagInFilters(oldName, newName);
        }}
        onTagDeleted={(tag) => {
          hideTagColumn(tag);
          removeTagFromFilters(tag);
        }}
      />
    </div>
  );
}
