import { CheckIcon, ChevronDownIcon } from "@heroicons/react/24/outline";
import { format, isSameDay, isSameYear } from "date-fns";
import { DayPicker, type DateRange } from "react-day-picker";
import { cn } from "@shellhub/design-system/cn";
import { Dropdown } from "@shellhub/design-system/primitives";
import SearchField from "@/components/common/fields/SearchField";
import { TOOLBAR_CONTROL } from "@/pages/devices/toolbar";
import { CALENDAR_CLASSNAMES } from "@/utils/styles";
import {
  SESSION_FILTER_CHOICES,
  SESSION_LOGIN_MAX_LENGTH,
  formatLocalDay,
  getCustomDays,
  type Choice,
  type SessionFilterParams,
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

function formatRangeDay(day: Date, today: Date) {
  return format(day, isSameYear(day, today) ? "MMM d" : "MMM d, yyyy");
}

function getRangeLabel(first: Date | null, last: Date | null, today: Date) {
  if (first && last && isSameDay(first, last)) return formatRangeDay(first, today);
  if (first && last)
    return `${formatRangeDay(first, today)} – ${formatRangeDay(last, today)}`;
  if (first) return `From ${formatRangeDay(first, today)}`;
  if (last) return `Until ${formatRangeDay(last, today)}`;
  return "Any";
}

function DaysMenu({
  from,
  to,
  onChange,
}: {
  from: string;
  to: string;
  onChange: (range: { from: string; to: string }) => void;
}) {
  const { first, last } = getCustomDays({ from, to });
  const today = new Date();

  return (
    <Dropdown mode="content" portal>
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(TOOLBAR_CONTROL, (first || last) && ACTIVE)}
        >
          Days: <span className="font-semibold">{getRangeLabel(first, last, today)}</span>
          <ChevronDownIcon className="w-3 h-3" strokeWidth={2} />
        </button>
      </Dropdown.Trigger>
      <Dropdown.Panel aria-label="Days" className="p-3 w-[300px]">
        <DayPicker
          mode="range"
          selected={
            first
              ? { from: first, to: last ?? undefined }
              : { from: last ?? undefined, to: undefined }
          }
          onSelect={(range?: DateRange) =>
            onChange({
              from: range?.from ? formatLocalDay(range.from) : "",
              to: range?.to ? formatLocalDay(range.to) : "",
            })
          }
          disabled={{ after: today }}
          endMonth={today}
          defaultMonth={last ?? first ?? today}
          showOutsideDays
          classNames={CALENDAR_CLASSNAMES}
        />
      </Dropdown.Panel>
    </Dropdown>
  );
}

/**
 * The Sessions page's filters: the exact login, status, login result, recording and start time,
 * each reporting its change through onChange or onSearch. Recorded shows only when paid, the custom
 * range's calendar only while it is chosen, and Clear filters only while filtering is true.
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
  onChange: (patch: Partial<SessionFilterParams>) => void;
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
        onChange={(next) => onChange({ status: next })}
      />
      <FilterMenu
        label="Auth"
        value={params.auth}
        options={getOptions("auth")}
        onChange={(next) => onChange({ auth: next })}
        danger={params.auth === "failed"}
      />
      {paid && (
        <FilterMenu
          label="Recorded"
          value={params.recorded}
          options={getOptions("recorded")}
          onChange={(next) => onChange({ recorded: next })}
        />
      )}
      <FilterMenu
        label="Started"
        value={params.started}
        options={getOptions("started")}
        onChange={(next) => onChange({ started: next })}
      />

      {params.started === "custom" && (
        <DaysMenu from={params.from} to={params.to} onChange={onChange} />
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
