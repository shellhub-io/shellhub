import {
  ClockIcon,
  ExclamationTriangleIcon,
  NoSymbolIcon,
} from "@heroicons/react/24/outline";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  listContainerActivities,
  listContainerActivitiesQueryKey,
  type ContainerActivity,
} from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyCell from "@/components/common/EmptyCell";
import SearchField from "@/components/common/fields/SearchField";
import PageHeader from "@/components/common/PageHeader";
import SegmentedTabs from "@/components/common/SegmentedTabs";
import { useNavSectionTitle } from "@/components/layout/navSections";
import { PolicyChip } from "@/components/policies/PolicyChips";
import { CHIP_ICON } from "@/components/policies/policyStyles";
import SessionPrincipal from "@/components/sessions/SessionPrincipal";
import { usePagedList } from "@/hooks/usePagedList";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { formatDateFull, formatDuration, formatRelative } from "@/utils/date";
import { PER_PAGE } from "@/utils/pagination";
import { OPERATIONS } from "../container-policies/containerPolicySchema";
import ActivityFilters from "./ActivityFilters";

const OUTCOMES = ["", "refused", "failed"] as const;
const OPERATION_FILTERS = [
  "",
  "view",
  ...OPERATIONS.map(({ value }) => value),
] as const;

type ActivityParams = {
  page: number;
  search: string;
  outcome: (typeof OUTCOMES)[number];
  operation: (typeof OPERATION_FILTERS)[number];
  principal: string;
  device: string;
};

const DEFAULTS: ActivityParams = {
  page: 1,
  search: "",
  outcome: "",
  operation: "",
  principal: "",
  device: "",
};

function OutcomeCell({ activity }: { activity: ContainerActivity }) {
  if (activity.outcome === "refused") {
    return (
      <span className="block max-w-xs">
        <PolicyChip
          tone="red"
          icon={<NoSymbolIcon className={CHIP_ICON} strokeWidth={2} />}
        >
          Refused
        </PolicyChip>
        <span className="mt-1 block text-xs text-text-muted">
          {activity.refusal}
        </span>
      </span>
    );
  }
  if (activity.outcome === "failed") {
    return (
      <PolicyChip
        tone="yellow"
        icon={<ExclamationTriangleIcon className={CHIP_ICON} strokeWidth={2} />}
        title="The Docker Engine turned it down."
      >
        Failed
      </PolicyChip>
    );
  }
  if (!activity.ended_at) {
    return (
      <PolicyChip title="It is still running, or nobody saw it end.">
        No end recorded
      </PolicyChip>
    );
  }
  return (
    <span className="text-xs font-mono text-text-secondary tabular-nums whitespace-nowrap">
      {formatDuration(activity.started_at, activity.ended_at, false)}
    </span>
  );
}

/**
 * The container activity page: what people did to the containers of the namespace's devices, and what
 * they were refused.
 */
export default function ContainerActivityPage() {
  const sectionTitle = useNavSectionTitle("/container-activity");
  const principalName = usePrincipalName();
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
    constraints: { outcome: OUTCOMES, operation: OPERATION_FILTERS },
    query: ({
      page,
      search,
      outcome,
      operation,
      principal,
      device,
    }: ActivityParams) =>
      paginatedQueryOptions(
        listContainerActivities,
        listContainerActivitiesQueryKey,
        {
          query: {
            page,
            per_page: PER_PAGE,
            ...(search && { "filters[container_name][contains]": search }),
            ...(outcome && { "filters[outcome][eq]": outcome }),
            ...(operation && { "filters[operation][eq]": operation }),
            ...(principal && { "filters[principal_id][eq]": principal }),
            ...(device && { "filters[device_uid][eq]": device }),
          },
        },
      ),
  });

  const filtered = [
    params.search,
    params.outcome,
    params.operation,
    params.principal,
    params.device,
  ].some(Boolean);

  const columns: Column<ContainerActivity>[] = [
    {
      key: "when",
      header: "When",
      render: (a) => (
        <span
          className="text-xs font-mono text-text-muted whitespace-nowrap"
          title={formatDateFull(a.started_at)}
        >
          {formatRelative(a.started_at)}
        </span>
      ),
    },
    {
      key: "who",
      header: "Who",
      render: (a) => (
        <span className="block space-y-1">
          <SessionPrincipal
            principal={a.principal}
            name={principalName(a.principal)}
          />
          <span className="block text-2xs font-mono text-text-muted">
            from {a.ip_address}
          </span>
        </span>
      ),
    },
    {
      key: "what",
      header: "What",
      render: (a) => (
        <span className="block max-w-md">
          <span className="text-sm font-medium text-text-primary">
            {a.action}
          </span>
          {a.target && (
            <span className="ml-1.5 text-xs font-mono text-text-secondary break-all">
              {a.target}
            </span>
          )}
          {a.command && (
            <code
              className="mt-0.5 block text-xs font-mono text-text-muted break-all line-clamp-2"
              title={a.command}
            >
              {a.command}
              {a.command_cut && "…"}
            </code>
          )}
        </span>
      ),
    },
    {
      key: "container",
      header: "Container",
      render: (a) =>
        a.container_id || a.container_name ? (
          <span
            className="text-sm text-text-primary break-all"
            title={a.container_id}
          >
            {a.container_name || a.container_id.slice(0, 12)}
          </span>
        ) : (
          <EmptyCell />
        ),
    },
    {
      key: "device",
      header: "Device",
      render: (a) => (
        <span className="text-sm text-text-secondary">{a.device_name}</span>
      ),
    },
    {
      key: "outcome",
      header: "Outcome",
      render: (a) => <OutcomeCell activity={a} />,
    },
  ];

  return (
    <div>
      <PageHeader
        icon={<ClockIcon className="w-6 h-6" />}
        overline={sectionTitle}
        title="Activity"
        description="What people did to containers, and what they were refused."
      />

      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-1 flex-wrap items-center gap-2">
          <SearchField
            value={params.search}
            onChange={setSearch}
            toolbar
            placeholder="Search by container name…"
            aria-label="Search activity by container name"
          />
          <ActivityFilters
            principal={params.principal}
            device={params.device}
            operation={params.operation}
            onPrincipalChange={(id) => setFilter("principal", id)}
            onDeviceChange={(uid) => setFilter("device", uid)}
            onOperationChange={(operation) =>
              setFilter("operation", operation as ActivityParams["operation"])
            }
          />
        </div>
        <SegmentedTabs
          label="Outcome"
          value={params.outcome}
          onChange={(outcome) => setFilter("outcome", outcome)}
          tabs={[
            { label: "All", value: "" },
            { label: "Refused", value: "refused" },
            { label: "Failed", value: "failed" },
          ]}
        />
      </div>

      <ApiErrorCallout error={error} />

      <DataTable
        columns={columns}
        data={rows}
        rowKey={(a) => a.id}
        isLoading={isLoading}
        isPlaceholderData={isPlaceholderData}
        loadingMessage="Loading container activity..."
        {...pagination}
        itemLabel="record"
        emptyMessage={
          filtered
            ? "No activity matches these filters"
            : "Nobody has used a container yet"
        }
      />
    </div>
  );
}
