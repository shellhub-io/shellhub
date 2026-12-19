import { CheckIcon, ChevronDownIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import SearchField from "@/components/common/fields/SearchField";
import { TOOLBAR_CONTROL } from "@/pages/devices/toolbar";
import {
  SESSION_FILTER_CHOICES,
  SESSION_LOGIN_MAX_LENGTH,
  type Choice,
  type SessionFilterParams,
  type SessionListParams,
} from "./sessionFilter";

const ACTIVE = "bg-primary/10 text-primary border-primary/25";
const DANGER = "bg-accent-red/10 text-accent-red border-accent-red/25";

const LABELS: {
  [K in keyof typeof SESSION_FILTER_CHOICES]: Record<Choice<K>, string>;
} = {
  status: { "": "Any", active: "Active", closed: "Closed" },
  auth: { "": "Any", accepted: "Accepted", failed: "Failed" },
  recorded: { "": "Any", yes: "Yes", no: "No" },
  started: {
    "": "Any time",
    "24h": "Last 24 hours",
    "7d": "Last 7 days",
    "30d": "Last 30 days",
    custom: "Custom range",
  },
};

function getOptions<K extends keyof typeof SESSION_FILTER_CHOICES>(key: K) {
  return SESSION_FILTER_CHOICES[key].map((value: Choice<K>) => ({
    value,
    label: LABELS[key][value],
  }));
}

function FilterMenu<V extends string>({
  label,
  value,
  options,
  onChange,
  danger = false,
}: {
  label: string;
  value: V;
  options: readonly { value: V; label: string }[];
  onChange: (next: V) => void;
  danger?: boolean;
}) {
  const current = options.find((o) => o.value === value) ?? options[0];

  return (
    <Dropdown mode="content" portal>
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            TOOLBAR_CONTROL,
            value !== "" && (danger ? DANGER : ACTIVE),
          )}
        >
          {label}: <span className="font-semibold">{current.label}</span>
          <ChevronDownIcon className="w-3 h-3" strokeWidth={2} />
        </button>
      </Dropdown.Trigger>
      <Dropdown.Panel aria-label={label} className="w-[180px]">
        {options.map((option) => (
          <Dropdown.Item
            key={option.value}
            label={option.label}
            onSelect={() => onChange(option.value)}
            className={cn(
              "justify-between",
              option.value === value && "text-primary font-medium",
            )}
          >
            {option.label}
            {option.value === value && (
              <CheckIcon className="w-3.5 h-3.5" strokeWidth={2} />
            )}
          </Dropdown.Item>
        ))}
      </Dropdown.Panel>
    </Dropdown>
  );
}

/**
 * The Sessions page's filters: the exact login, status, login result, recording and start time,
 * each reporting its change through onChange or onSearch. Recorded shows only when paid, the custom
 * range's days only while it is chosen, and Clear filters only while filtering is true.
 */
export default function SessionFilterBar({
  params,
  paid,
  filtering,
  onSearch,
  onChange,
  onClear,
}: {
  params: SessionFilterParams;
  paid: boolean;
  filtering: boolean;
  onSearch: (login: string) => void;
  onChange: <K extends keyof SessionFilterParams>(
    key: K,
    value: SessionListParams[K],
  ) => void;
  onClear: () => void;
}) {
  return (
    <div className="flex flex-wrap items-center gap-2 mb-5 animate-fade-in">
      <SearchField
        toolbar
        className="sm:w-64"
        value={params.search}
        onChange={onSearch}
        placeholder="Login (exact match)"
        maxLength={SESSION_LOGIN_MAX_LENGTH}
        aria-label="Filter sessions by login"
      />

      <FilterMenu
        label="Status"
        value={params.status}
        options={getOptions("status")}
        onChange={(next) => onChange("status", next)}
      />
      <FilterMenu
        label="Auth"
        value={params.auth}
        options={getOptions("auth")}
        onChange={(next) => onChange("auth", next)}
        danger={params.auth === "failed"}
      />
      {paid && (
        <FilterMenu
          label="Recorded"
          value={params.recorded}
          options={getOptions("recorded")}
          onChange={(next) => onChange("recorded", next)}
        />
      )}
      <FilterMenu
        label="Started"
        value={params.started}
        options={getOptions("started")}
        onChange={(next) => onChange("started", next)}
      />

      {params.started === "custom" && (
        <span className="inline-flex items-center gap-1.5">
          <input
            type="date"
            aria-label="Started from"
            className={TOOLBAR_CONTROL}
            value={params.from}
            max={params.to || undefined}
            onChange={(e) => onChange("from", e.target.value)}
          />
          <span className="text-2xs font-mono uppercase tracking-label text-text-muted">
            to
          </span>
          <input
            type="date"
            aria-label="Started to"
            className={TOOLBAR_CONTROL}
            value={params.to}
            min={params.from || undefined}
            onChange={(e) => onChange("to", e.target.value)}
          />
        </span>
      )}

      {filtering && (
        <button
          type="button"
          onClick={onClear}
          className="h-9 px-2 text-xs font-semibold text-primary hover:text-primary-light transition-colors"
        >
          Clear filters
        </button>
      )}
    </div>
  );
}
