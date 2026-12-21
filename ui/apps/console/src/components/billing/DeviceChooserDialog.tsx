import {
  CheckIcon,
  XMarkIcon,
  ExclamationTriangleIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import {
  Button,
  Callout,
  IconButton,
} from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { startTransition, useEffect, useId, useRef, useState } from "react";
import { useNavigate } from "react-router-dom";
import { isSdkError } from "@/api/errors";
import { choiceDevicesMutation, getDevicesMostUsedOptions } from "@/client";
import DialogHeader from "@/components/common/DialogHeader";
import CheckboxField from "@/components/common/fields/CheckboxField";
import SearchField from "@/components/common/fields/SearchField";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useDevices, type NormalizedDevice } from "@/hooks/useDevices";
import {
  useInvalidateByIds,
  DEVICE_STATUS_QUERIES,
} from "@/hooks/useInvalidateQueries";
import { useTableSort } from "@/hooks/useTableSort";
import { normalizeDeviceTags } from "@/utils/deviceTags";
import { pageCount } from "@/utils/pagination";
import BaseDialog from "../common/BaseDialog";
import DataTable, { type Column } from "../common/DataTable";
import DistroIcon from "../common/DistroIcon";
import LastSeenCell from "../common/LastSeenCell";
import OnlineDot from "../common/OnlineDot";
import { FREE_TIER_DEVICE_LIMIT } from "./DeviceChooserTrigger";

const DEVICES_PER_PAGE = 5;

type TabId = "suggested" | "all";

interface DeviceChooserDialogProps {
  open: boolean;
  onClose: () => void;
}

function OsCell({ info }: { info?: NormalizedDevice["info"] }) {
  return (
    <div className="flex items-center gap-2 min-w-0">
      <DistroIcon id={info?.id ?? ""} className="text-base shrink-0" />
      <span className="text-xs text-text-secondary truncate">
        {info?.pretty_name ?? "Unknown"}
      </span>
    </div>
  );
}

/**
 * Asks which devices to keep when a namespace is over its free-tier limit. The devices not
 * chosen lose their place, so this is a decision the user has to make rather than one that can
 * be deferred.
 */
export default function DeviceChooserDialog({
  open,
  onClose,
}: DeviceChooserDialogProps) {
  const navigate = useNavigate();
  const titleId = useId();
  const descriptionId = useId();
  const suggestedTabId = useId();
  const allTabId = useId();
  const suggestedPanelId = useId();
  const allPanelId = useId();

  const invalidateChosen = useInvalidateByIds(...DEVICE_STATUS_QUERIES);
  const choice = useMutation({
    ...choiceDevicesMutation(),
    onSuccess: invalidateChosen,
  });
  const {
    data: mostUsed,
    isLoading: suggestedLoading,
    error: suggestedError,
  } = useQuery({ ...getDevicesMostUsedOptions(), enabled: open });
  const suggested = (mostUsed ?? []).map(normalizeDeviceTags);

  const suggestedEmpty =
    !suggestedLoading && !suggestedError && suggested.length === 0;

  const [userTab, setUserTab] = useState<TabId | null>(null);
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<NormalizedDevice[]>([]);
  const [error, setError] = useState<string | null>(null);
  const { sortBy, orderBy, handleSort } = useTableSort<"name" | "last_seen">({
    defaultField: "last_seen",
    onSortChange: () => setPage(1),
  });
  const inFlightRef = useRef(false);

  const tab: TabId = suggestedEmpty ? "all" : (userTab ?? "suggested");

  const debouncedSearch = useDebouncedValue(search);

  const {
    devices: allDevices,
    totalCount,
    isLoading: allLoading,
    isPlaceholderData: allPlaceholder,
  } = useDevices({
    page,
    perPage: DEVICES_PER_PAGE,
    status: "accepted",
    search: debouncedSearch,
    enabled: tab === "all",
    keepPreviousPage: true,
    sortBy,
    orderBy,
  });

  const totalPages = Math.max(1, pageCount(totalCount, DEVICES_PER_PAGE));

  useEffect(() => {
    if (tab === "all" && !allLoading && !allPlaceholder && page > totalPages)
      setPage(totalPages);
  }, [tab, allLoading, allPlaceholder, page, totalPages]);

  const toggleSelected = (device: NormalizedDevice) => {
    if (userTab === null) setUserTab("all");
    setSelected((prev) => {
      const exists = prev.some((d) => d.uid === device.uid);
      if (exists) return prev.filter((d) => d.uid !== device.uid);
      if (prev.length >= FREE_TIER_DEVICE_LIMIT) return prev;
      return [...prev, device];
    });
  };

  const handleSearchChange = (value: string) => {
    setSearch(value);
    setPage(1);
    setError(null);
  };

  const handleTabChange = (next: TabId) => {
    setError(null);
    if (next === "suggested") setSelected([]);
    startTransition(() => setUserTab(next));
  };

  const acceptDisabled =
    (tab === "suggested" && suggested.length === 0) ||
    (tab === "all" && selected.length === 0);

  const accept = async () => {
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    setError(null);
    try {
      const choices = (tab === "suggested" ? suggested : selected).map(
        (d) => d.uid,
      );
      if (choices.length === 0) return;
      await choice.mutateAsync({ body: { choices } });
      onClose();
    } catch (err) {
      const status = isSdkError(err) ? err.status : undefined;
      setError(
        status === 403
          ? "You don't have permission to choose devices for this namespace."
          : "We couldn't save your selection. Please try again in a few moments.",
      );
    } finally {
      inFlightRef.current = false;
    }
  };

  const goSubscribe = () => {
    onClose();
    void navigate("/settings/billing");
  };

  const canClose = () => !choice.isPending;

  return (
    <BaseDialog
      open={open}
      onClose={onClose}
      canClose={canClose}
      size="md"
      aria-labelledby={titleId}
      aria-describedby={descriptionId}
    >
      <DialogHeader
        icon={<ExclamationTriangleIcon />}
        iconColor="yellow"
        title="Update account or select three devices"
        description="Your namespace has more than three accepted devices and no active subscription. Subscribe to ShellHub Cloud to keep them all, or pick three devices to stay accepted; the rest move to pending."
        titleId={titleId}
        descriptionId={descriptionId}
      />

      <SegmentedTabs
        variant="underline"
        className="px-6 mt-4"
        label="Device chooser tabs"
        value={tab}
        onChange={handleTabChange}
        tabs={[
          {
            label: "Suggested",
            value: "suggested",
            disabled: suggestedEmpty,
            panel: { tabId: suggestedTabId, panelId: suggestedPanelId },
          },
          {
            label: "All",
            value: "all",
            panel: { tabId: allTabId, panelId: allPanelId },
          },
        ]}
      />

      <main className="flex-auto overflow-y-auto px-6 min-h-0">
        {tab === "suggested" && (
          <section
            id={suggestedPanelId}
            role="tabpanel"
            aria-labelledby={suggestedTabId}
            className="py-4 space-y-3"
          >
            {suggestedError ? (
              <Callout variant="error">
                We couldn't load the suggested devices. Switch to All or try
                again.
              </Callout>
            ) : null}
            <SuggestedTab devices={suggested} isLoading={suggestedLoading} />
          </section>
        )}

        {tab === "all" && (
          <section
            id={allPanelId}
            role="tabpanel"
            aria-labelledby={allTabId}
            className="py-4 space-y-4"
          >
            <SearchField
              full
              value={search}
              onChange={handleSearchChange}
              placeholder="Search by hostname..."
              aria-label="Search devices by hostname"
            />
            <AllTab
              devices={allDevices}
              isLoading={allLoading}
              isPlaceholderData={allPlaceholder}
              selected={selected}
              onToggle={toggleSelected}
              page={page}
              totalPages={totalPages}
              totalCount={totalCount}
              onPageChange={setPage}
              sortField={sortBy}
              sortOrder={orderBy}
              onSort={handleSort}
            />
            <SelectedChips
              selected={selected}
              onRemove={(d) => toggleSelected(d)}
            />
            <SelectionStatus
              count={selected.length}
              max={FREE_TIER_DEVICE_LIMIT}
            />
          </section>
        )}
      </main>

      {error && (
        <Callout variant="error" className="mx-6 mt-3">
          {error}
        </Callout>
      )}

      <footer className="px-6 py-4 mt-4 border-t border-border shrink-0 flex items-center justify-end gap-2">
        <Button variant="ghost" onClick={onClose} disabled={choice.isPending}>
          Cancel
        </Button>
        <Button
          variant="secondary"
          onClick={goSubscribe}
          disabled={choice.isPending}
        >
          Subscribe
        </Button>
        <Button
          loading={choice.isPending}
          disabled={acceptDisabled}
          onClick={() => void accept()}
        >
          {choice.isPending ? "Saving…" : "Accept"}
        </Button>
      </footer>
    </BaseDialog>
  );
}

function deviceColumns(
  selectCell: (d: NormalizedDevice) => React.ReactNode,
  sortable: boolean,
): Column<NormalizedDevice>[] {
  return [
    {
      key: "selected",
      header: "",
      headerClassName: "w-10",
      render: selectCell,
    },
    {
      key: "online",
      header: "",
      headerClassName: "w-8",
      render: (d) => <OnlineDot online={d.online} />,
    },
    {
      key: "name",
      header: "Hostname",
      sortable,
      render: (d) => (
        <span
          className="text-sm font-medium text-text-primary block truncate max-w-[220px]"
          title={d.name}
        >
          {d.name}
        </span>
      ),
    },
    {
      key: "os",
      header: "Operating System",
      render: (d) => <OsCell info={d.info} />,
    },
    {
      key: "last_seen",
      header: "Last Seen",
      sortable,
      render: (d) => <LastSeenCell value={d.last_seen} />,
    },
  ];
}

function SuggestedTab({
  devices,
  isLoading,
}: {
  devices: NormalizedDevice[];
  isLoading: boolean;
}) {
  const columns = deviceColumns(
    () => (
      <span
        aria-hidden="true"
        className="inline-flex items-center justify-center w-4 h-4 rounded border border-primary bg-primary text-white"
      >
        <CheckIcon className="w-3 h-3" />
      </span>
    ),
    false,
  );

  return (
    <DataTable<NormalizedDevice>
      columns={columns}
      data={devices}
      rowKey={(d, i) => d.uid ?? `suggested-${i}`}
      isLoading={isLoading}
      loadingMessage="Loading suggested devices…"
      emptyMessage="No suggested devices to show."
      label="Suggested devices"
    />
  );
}

interface AllTabProps {
  devices: NormalizedDevice[];
  isLoading: boolean;
  isPlaceholderData: boolean;
  selected: NormalizedDevice[];
  onToggle: (d: NormalizedDevice) => void;
  page: number;
  totalPages: number;
  totalCount: number;
  onPageChange: (page: number) => void;
  sortField: string;
  sortOrder: "asc" | "desc";
  onSort: (field: string) => void;
}

function AllTab({
  devices,
  isLoading,
  isPlaceholderData,
  selected,
  onToggle,
  page,
  totalPages,
  totalCount,
  onPageChange,
  sortField,
  sortOrder,
  onSort,
}: AllTabProps) {
  const isSelected = (d: NormalizedDevice) =>
    selected.some((s) => s.uid === d.uid);
  const atLimit = selected.length >= FREE_TIER_DEVICE_LIMIT;

  const columns = deviceColumns((d) => {
    const checked = isSelected(d);
    const disabled = !checked && atLimit;
    return (
      <CheckboxField
        id={`device-select-${d.uid}`}
        label={`Select ${d.name ?? "device"}`}
        hideLabel
        checked={checked}
        disabled={disabled}
        onChange={() => onToggle(d)}
      />
    );
  }, true);

  return (
    <DataTable<NormalizedDevice>
      columns={columns}
      data={devices}
      rowKey={(d, i) => d.uid ?? `all-${i}`}
      isLoading={isLoading}
      isPlaceholderData={isPlaceholderData}
      loadingMessage="Loading devices…"
      emptyMessage="No devices match your search."
      label="All accepted devices"
      page={page}
      totalPages={totalPages}
      totalCount={totalCount}
      itemLabel="device"
      onPageChange={onPageChange}
      sortField={sortField}
      sortOrder={sortOrder}
      onSort={onSort}
    />
  );
}

function SelectedChips({
  selected,
  onRemove,
}: {
  selected: NormalizedDevice[];
  onRemove: (d: NormalizedDevice) => void;
}) {
  if (selected.length === 0) return null;
  return (
    <ul
      aria-label="Selected devices"
      className="flex flex-wrap gap-1.5 list-none p-0 m-0"
    >
      {selected.map((d) => (
        <li
          key={d.uid}
          className="inline-flex items-center gap-1 bg-card border border-border rounded px-1.5 py-0.5 text-xs text-text-secondary"
        >
          <span className="truncate max-w-[180px]">{d.name}</span>
          <IconButton
            size="sm"
            aria-label={`Remove ${d.name ?? "device"} from selection`}
            onClick={() => onRemove(d)}
          >
            <XMarkIcon className="w-3 h-3" strokeWidth={2.5} />
          </IconButton>
        </li>
      ))}
    </ul>
  );
}

function SelectionStatus({ count, max }: { count: number; max: number }) {
  const tone =
    count === 0
      ? "text-accent-yellow"
      : count === max
        ? "text-accent-green"
        : "text-text-muted";
  return (
    <p
      // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
      role="status"
      aria-live="polite"
      className={cn("text-2xs font-mono tabular-nums", tone)}
    >
      {count} of {max} selected
    </p>
  );
}
