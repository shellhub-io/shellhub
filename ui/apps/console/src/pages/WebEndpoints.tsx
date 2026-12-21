import {
  XMarkIcon,
  ServerStackIcon,
  ArrowsRightLeftIcon,
  ExclamationCircleIcon,
  GlobeAltIcon,
  LockClosedIcon,
  TrashIcon,
  LinkIcon,
  ClockIcon,
  PlusIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import {
  Badge,
  Button,
  Dropdown,
  IconButton,
  Toggle,
} from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState, SubmitEvent } from "react";
import { isSdkError } from "@/api/errors";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  createWebEndpointMutation,
  deleteWebEndpointMutation,
  listWebEndpoints,
  listWebEndpointsQueryKey,
  type Webendpoint,
} from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import { SKELETON_HIDDEN_CLASS } from "@/components/common/DataTable";
import EmptyState from "@/components/common/EmptyState";
import CheckboxField from "@/components/common/fields/CheckboxField";
import FormRootError from "@/components/common/fields/FormRootError";
import InputField from "@/components/common/fields/InputField";
import NumericInput from "@/components/common/fields/NumericInput";
import RadioGroupField from "@/components/common/fields/RadioGroupField";
import RadioPill from "@/components/common/fields/RadioPill";
import SearchField from "@/components/common/fields/SearchField";
import Modal from "@/components/common/Modal";
import ObjectName from "@/components/common/ObjectName";
import PageHeader from "@/components/common/PageHeader";
import PageLoader from "@/components/common/PageLoader";
import Pagination from "@/components/common/Pagination";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useNavSectionTitle } from "@/components/layout/navSections";
import { useDebouncedValue } from "@/hooks/useDebouncedValue";
import { useDevices, type NormalizedDevice } from "@/hooks/useDevices";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { usePagedList } from "@/hooks/usePagedList";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { useRowAction } from "@/hooks/useRowAction";
import { formatRelative, formatDateShort, isUnsetTime } from "@/utils/date";
import { propertyFilter, toBase64Json } from "@/utils/encoding";
import { PER_PAGE } from "@/utils/pagination";
import { LABEL, LABEL_BASE } from "@/utils/styles";

function neverExpires(expiresIn: string): boolean {
  return isUnsetTime(expiresIn);
}

function isExpired(expiresIn: string): boolean {
  if (neverExpires(expiresIn)) return false;
  return new Date(expiresIn).getTime() < Date.now();
}

function formatExpiration(expiresIn: string): string {
  if (neverExpires(expiresIn)) return "Never expires";
  const d = new Date(expiresIn);
  const now = new Date();
  if (d.getTime() < now.getTime()) {
    return `Expired ${formatRelative(expiresIn)}`;
  }
  const diffMs = d.getTime() - now.getTime();
  const diffMins = Math.floor(diffMs / 60000);
  if (diffMins < 60) return `${diffMins}m remaining`;
  const diffHrs = Math.floor(diffMins / 60);
  if (diffHrs < 24) return `${diffHrs}h remaining`;
  const diffDays = Math.floor(diffHrs / 24);
  if (diffDays < 30) return `${diffDays}d remaining`;
  return formatDateShort(expiresIn);
}

function isValidIPv4(ip: string): boolean {
  const parts = ip.split(".");
  if (parts.length !== 4) return false;
  return parts.every((p) => {
    const n = Number(p);
    return /^\d{1,3}$/.test(p) && n >= 0 && n <= 255;
  });
}

function isValidIPv6(ip: string): boolean {
  return /^([0-9a-fA-F]{0,4}:){2,7}[0-9a-fA-F]{0,4}$/.test(ip) || ip === "::1";
}

function isValidHost(host: string): boolean {
  return isValidIPv4(host) || isValidIPv6(host);
}

function isValidFQDN(domain: string): boolean {
  return /^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}$/.test(
    domain,
  );
}

const MAX_CUSTOM_TTL = 2147483647;

function DeviceSelector({
  selected,
  onChange,
  error,
}: {
  selected: NormalizedDevice | null;
  onChange: (device: NormalizedDevice | null) => void;
  error?: string;
}) {
  const [search, setSearch] = useState("");
  const debouncedSearch = useDebouncedValue(search.trim());
  const { devices, isLoading: loading } = useDevices({
    page: 1,
    perPage: 20,
    status: "accepted",
    search: debouncedSearch,
  });

  return (
    <div>
      <Dropdown mode="combobox" placement="bottom">
        <Dropdown.Anchor
          className={cn(
            "flex items-center min-h-[42px] px-3.5 py-2 bg-card border rounded-lg cursor-text transition-all",
            "border-border",
            error && "border-accent-red/50",
          )}
        >
          {selected ? (
            <div className="flex items-center gap-2 flex-1 min-w-0">
              <span
                className={cn(
                  "w-2 h-2 rounded-full shrink-0",
                  selected.online ? "bg-accent-green" : "bg-text-muted/40",
                )}
              />
              <span className="text-sm text-text-primary truncate">
                {selected.name}
              </span>
              <IconButton
                size="sm"
                aria-label="Clear selected device"
                className="ml-auto"
                onClick={(e) => {
                  e.stopPropagation();
                  onChange(null);
                  setSearch("");
                }}
              >
                <XMarkIcon className="w-3.5 h-3.5" strokeWidth={2} />
              </IconButton>
            </div>
          ) : (
            <Dropdown.Input
              value={search}
              onChange={(val) => setSearch(val)}
              placeholder="Search devices..."
              className="flex-1 bg-transparent text-sm text-text-primary placeholder:text-text-secondary outline-none"
            />
          )}
        </Dropdown.Anchor>
        {!selected && (
          <Dropdown.Panel className="max-h-48">
            {loading ? (
              <div className="px-3 py-2 text-xs text-text-muted">
                Loading devices...
              </div>
            ) : devices.length === 0 ? (
              <div className="px-3 py-2 text-xs text-text-muted">
                No devices found
              </div>
            ) : (
              devices.map((dev) => (
                <Dropdown.Item
                  key={dev.uid}
                  label={dev.name}
                  onSelect={() => {
                    onChange(dev);
                    setSearch("");
                  }}
                  className="px-3 py-2 text-sm gap-2"
                >
                  <span
                    className={cn(
                      "w-2 h-2 rounded-full shrink-0",
                      dev.online ? "bg-accent-green" : "bg-text-muted/40",
                    )}
                  />
                  <span className="truncate">{dev.name}</span>
                  <span className="text-2xs text-text-muted font-mono ml-auto shrink-0">
                    {dev.uid.slice(0, 8)}
                  </span>
                </Dropdown.Item>
              ))
            )}
          </Dropdown.Panel>
        )}
      </Dropdown>
      {error && <p className="mt-1 text-2xs text-accent-red">{error}</p>}
    </div>
  );
}

const EXPIRATION_PRESETS = [
  { label: "1 min", value: 60 },
  { label: "5 min", value: 300 },
  { label: "15 min", value: 900 },
  { label: "1 hour", value: 3600 },
  { label: "1 day", value: 86400 },
  { label: "1 week", value: 604800 },
  { label: "1 month", value: 2624016 },
] as const;

function TimeoutSelector({
  value,
  error,
  onChange,
  onErrorChange,
}: {
  value: string;
  error: string | null;
  onChange: (v: string) => void;
  onErrorChange: (error: string | null) => void;
}) {
  const hasExpiration = value !== "-1";
  const [isEditingCustom, setIsEditingCustom] = useState(false);

  const handleToggle = (enabled: boolean) => {
    onChange(enabled ? "3600" : "-1");
    setIsEditingCustom(false);
    onErrorChange(null);
  };

  const handleExpirationChange = (next: string) => {
    onErrorChange(null);
    if (next === "custom") {
      setIsEditingCustom(true);
      return;
    }
    setIsEditingCustom(false);
    onChange(next);
  };

  const handleCustomValueChange = (inputValue: string) => {
    onChange(inputValue);

    const numValue = parseInt(inputValue, 10);
    let customError: string | null = null;
    if (isNaN(numValue) || numValue < 1)
      customError = "Must be at least 1 second";
    else if (numValue > MAX_CUSTOM_TTL)
      customError = `Maximum is ${MAX_CUSTOM_TTL}`;

    onErrorChange(customError);
  };

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <span id="endpoint-expiration-label" className={LABEL_BASE}>
          Set expiration
        </span>
        <Toggle
          enabled={hasExpiration}
          onChange={handleToggle}
          aria-labelledby="endpoint-expiration-label"
        />
      </div>

      {hasExpiration ? (
        <div className="space-y-2.5">
          <RadioGroupField
            labelledBy="endpoint-expiration-label"
            value={isEditingCustom ? "custom" : value}
            onChange={handleExpirationChange}
            containerClassName="flex flex-wrap gap-1.5"
          >
            {EXPIRATION_PRESETS.map((preset) => (
              <RadioPill
                key={preset.value}
                value={String(preset.value)}
                label={preset.label}
              />
            ))}
            <RadioPill value="custom" label="Custom" />
          </RadioGroupField>

          {isEditingCustom && (
            <NumericInput
              id="endpoint-custom-ttl"
              label="Custom TTL in seconds"
              hideLabel
              value={value}
              onChange={handleCustomValueChange}
              placeholder="Value in seconds"
              variant="mono"
              error={error || undefined}
            />
          )}
        </div>
      ) : (
        <p className="text-2xs text-text-muted">
          This endpoint will never expire.
        </p>
      )}
    </div>
  );
}

function EndpointModal({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const invalidateEndpoints = useInvalidateByIds("listWebEndpoints");
  const createEndpoint = useMutation({
    ...createWebEndpointMutation(),
    onSuccess: invalidateEndpoints,
  });

  const [device, setDevice] = useState<NormalizedDevice | null>(null);
  const [hostMode, setHostMode] = useState<"localhost" | "custom">("localhost");
  const [host, setHost] = useState("127.0.0.1");
  const [port, setPort] = useState("");
  const [ttl, setTtl] = useState("-1");
  const [ttlError, setTtlError] = useState<string | null>(null);
  const [tlsEnabled, setTlsEnabled] = useState(false);
  const [tlsVerify, setTlsVerify] = useState(false);
  const [tlsDomain, setTlsDomain] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useResetOnOpen(open, () => {
    setDevice(null);
    setHostMode("localhost");
    setHost("127.0.0.1");
    setPort("");
    setTtl("-1");
    setTtlError(null);
    setTlsEnabled(false);
    setTlsVerify(false);
    setTlsDomain("");
    setSubmitting(false);
    setError(null);
  });

  const hostError =
    host && !isValidHost(host)
      ? "Enter a valid IPv4 or IPv6 address"
      : undefined;
  const portNum = parseInt(port, 10);
  const portError =
    port && (isNaN(portNum) || portNum < 1 || portNum > 65535)
      ? "Port must be 1-65535"
      : undefined;
  const tlsDomainError =
    tlsDomain && !isValidFQDN(tlsDomain)
      ? "Enter a valid hostname (e.g. app.example.com)"
      : undefined;

  const confirmDisabled =
    !device ||
    !host.trim() ||
    !!hostError ||
    !port.trim() ||
    !!portError ||
    !!ttlError ||
    !!tlsDomainError ||
    (tlsEnabled && !tlsDomain.trim());

  const handleSubmit = async (e?: SubmitEvent) => {
    e?.preventDefault();
    if (confirmDisabled) return;
    setError(null);
    setSubmitting(true);
    try {
      const domain = tlsDomain.trim();
      const hasTlsConfig = tlsEnabled || domain !== "";
      await createEndpoint.mutateAsync({
        body: {
          uid: device.uid,
          host: host.trim(),
          port: portNum,
          ttl: parseInt(ttl, 10),
          ...(hasTlsConfig
            ? {
                tls: {
                  enabled: tlsEnabled,
                  verify: tlsVerify,
                  domain,
                },
              }
            : {}),
        },
      });
      onClose();
    } catch (err: unknown) {
      if (isSdkError(err) && err.status === 409) {
        setError("A web endpoint with this configuration already exists.");
      } else {
        setError(
          err instanceof Error ? err.message : "Failed to create web endpoint",
        );
      }
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      size="lg"
      open={open}
      onClose={onClose}
      icon={<GlobeAltIcon />}
      title="New web endpoint"
      description="Tunnel HTTP traffic to a service on your device."
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="submit"
            loading={submitting}
            disabled={confirmDisabled}
            onClick={() => void handleSubmit()}
          >
            {submitting ? "Creating..." : "Create Endpoint"}
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-5">
        <div>
          <span className={LABEL}>Device</span>
          <DeviceSelector
            selected={device}
            onChange={setDevice}
            error={!device && error ? "Select a device" : undefined}
          />
        </div>

        <div>
          <span id="endpoint-target-label" className={LABEL}>
            Target
          </span>
          <div
            role="radiogroup"
            aria-labelledby="endpoint-target-label"
            className="space-y-2"
          >
            <label
              className={cn(
                "relative block p-4 rounded-lg border transition-all cursor-pointer focus-within:ring-2 focus-within:ring-primary/40",
                hostMode === "localhost"
                  ? "bg-primary/[0.06] border-primary/30"
                  : "bg-card/50 border-border hover:border-border-light",
              )}
            >
              <input
                type="radio"
                name="endpoint-target"
                value="localhost"
                checked={hostMode === "localhost"}
                onChange={() => {
                  setHostMode("localhost");
                  setHost("127.0.0.1");
                }}
                className="sr-only"
              />
              <div className="flex gap-3.5">
                <div
                  aria-hidden="true"
                  className={cn(
                    "shrink-0 w-10 h-10 rounded-lg flex items-center justify-center transition-colors",
                    hostMode === "localhost"
                      ? "bg-primary/15"
                      : "bg-hover-medium",
                  )}
                >
                  <ServerStackIcon
                    className={cn(
                      "w-5 h-5 transition-colors",
                      hostMode === "localhost"
                        ? "text-primary"
                        : "text-text-muted",
                    )}
                  />
                </div>
                <div className="min-w-0 flex-1">
                  <span
                    className={cn(
                      "text-sm font-semibold transition-colors",
                      hostMode === "localhost"
                        ? "text-primary"
                        : "text-text-primary",
                    )}
                  >
                    Localhost
                  </span>
                  <p className="text-2xs text-text-muted leading-relaxed mt-0.5">
                    Service running on the device itself.
                  </p>
                </div>
              </div>
              {hostMode === "localhost" && (
                <div className="grid grid-cols-[1fr,100px] gap-2 mt-3 pt-3 border-t border-primary/10">
                  <InputField
                    id="endpoint-localhost-address"
                    label="Localhost address"
                    hideLabel
                    readOnly
                    value="127.0.0.1"
                    onChange={() => {}}
                    variant="mono"
                    tabIndex={-1}
                  />
                  <NumericInput
                    id="endpoint-localhost-port"
                    label="Port"
                    hideLabel
                    value={port}
                    onChange={setPort}
                    placeholder="Port"
                    variant="mono"
                    error={portError}
                  />
                </div>
              )}
            </label>

            <label
              className={cn(
                "relative block p-4 rounded-lg border transition-all cursor-pointer focus-within:ring-2 focus-within:ring-primary/40",
                hostMode === "custom"
                  ? "bg-primary/[0.06] border-primary/30"
                  : "bg-card/50 border-border hover:border-border-light",
              )}
            >
              <input
                type="radio"
                name="endpoint-target"
                value="custom"
                checked={hostMode === "custom"}
                onChange={() => {
                  setHostMode("custom");
                  setHost("");
                }}
                className="sr-only"
              />
              <div className="flex gap-3.5">
                <div
                  aria-hidden="true"
                  className={cn(
                    "shrink-0 w-10 h-10 rounded-lg flex items-center justify-center transition-colors",
                    hostMode === "custom" ? "bg-primary/15" : "bg-hover-medium",
                  )}
                >
                  <ArrowsRightLeftIcon
                    className={cn(
                      "w-5 h-5 transition-colors",
                      hostMode === "custom"
                        ? "text-primary"
                        : "text-text-muted",
                    )}
                  />
                </div>
                <div className="min-w-0 flex-1">
                  <span
                    className={cn(
                      "text-sm font-semibold transition-colors",
                      hostMode === "custom"
                        ? "text-primary"
                        : "text-text-primary",
                    )}
                  >
                    Local network
                  </span>
                  <p className="text-2xs text-text-muted leading-relaxed mt-0.5">
                    Proxy to another host on the device's local network.
                  </p>
                </div>
              </div>
              {hostMode === "custom" && (
                <div className="flex items-start gap-2 mt-3 pt-3 border-t border-primary/10">
                  <div className="flex-1">
                    <InputField
                      id="endpoint-custom-host"
                      label="Custom host"
                      hideLabel
                      value={host}
                      onChange={setHost}
                      placeholder="e.g. 192.168.1.100"
                      variant="mono"
                      error={hostError}
                    />
                  </div>
                  <div className="w-24">
                    <NumericInput
                      id="endpoint-custom-port"
                      label="Port"
                      hideLabel
                      value={port}
                      onChange={setPort}
                      placeholder="Port"
                      variant="mono"
                      error={portError}
                    />
                  </div>
                </div>
              )}
            </label>
          </div>
        </div>

        <div className="border border-border rounded-lg p-4">
          <TimeoutSelector
            value={ttl}
            error={ttlError}
            onChange={setTtl}
            onErrorChange={setTtlError}
          />
        </div>

        <div className="border border-border rounded-lg p-4 space-y-3">
          <span className={LABEL}>TLS</span>
          <div className="flex items-center justify-between">
            <span
              id="endpoint-tls-https-label"
              className="text-sm text-text-secondary"
            >
              Service on the device uses HTTPS
            </span>
            <Toggle
              enabled={tlsEnabled}
              onChange={setTlsEnabled}
              aria-labelledby="endpoint-tls-https-label"
            />
          </div>
          <p className="text-2xs text-text-muted leading-relaxed">
            Enable when the service on the device listens over HTTPS. The proxy
            will complete a TLS handshake to that service before forwarding the
            request.
          </p>

          {tlsEnabled && (
            <div className="pt-3 border-t border-border/50">
              <CheckboxField
                id="endpoint-tls-verify"
                label="Verify device certificate"
                description="Reject connections if the device's certificate is untrusted or expired. Disable only for self-signed certificates."
                checked={tlsVerify}
                onChange={setTlsVerify}
              />
            </div>
          )}

          <div className="pt-3 border-t border-border/50">
            <InputField
              id="endpoint-tls-domain"
              label="Service hostname"
              labelAdornment={
                tlsEnabled ? (
                  <span aria-label="required" className="text-accent-red">
                    *
                  </span>
                ) : undefined
              }
              value={tlsDomain}
              onChange={setTlsDomain}
              placeholder="e.g. app.example.com"
              variant="mono"
              required={tlsEnabled}
              hint="Sent as the Host header. Useful when the service validates Host or redirects to a canonical hostname. Also used as SNI when TLS is on (then required)."
              error={tlsDomainError}
            />
          </div>
        </div>

        <FormRootError message={error} />
      </form>
    </Modal>
  );
}

function EndpointCard({
  endpoint,
  onDelete,
}: {
  endpoint: Webendpoint;
  onDelete: () => void;
}) {
  const expired = isExpired(endpoint.expires_in);
  const never = neverExpires(endpoint.expires_in);
  const fullUrl = `${window.location.protocol}//${endpoint.full_address}`;

  return (
    <div
      className={cn(
        "group bg-card border rounded-xl p-4 hover:bg-hover-subtle transition-all",
        expired
          ? "border-accent-yellow/30"
          : "border-border hover:border-border-light",
      )}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex items-start gap-3.5 min-w-0 flex-1">
          <div
            className={cn(
              "shrink-0 w-9 h-9 rounded-lg flex items-center justify-center mt-0.5",
              expired ? "bg-accent-yellow/10" : "bg-primary/10",
            )}
          >
            <GlobeAltIcon
              className={cn(
                "w-4.5 h-4.5",
                expired ? "text-accent-yellow" : "text-primary",
              )}
            />
          </div>
          <div className="min-w-0 flex-1">
            <h3 className="text-sm font-semibold text-text-primary truncate">
              {endpoint.device?.name || endpoint.device_uid}
            </h3>

            <div className="mt-1">
              <a
                href={fullUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="text-2xs font-mono text-primary hover:text-primary/80 truncate block max-w-[320px] transition-colors"
                title={fullUrl}
              >
                {fullUrl}
              </a>
            </div>

            <div className="flex flex-wrap items-center gap-2 mt-2.5">
              <span className="inline-flex items-center gap-1 px-1.5 py-0.5 bg-hover-medium text-text-muted text-2xs rounded font-mono">
                <ServerStackIcon className="w-2.5 h-2.5" strokeWidth={2} />
                {endpoint.host}:{endpoint.port}
              </span>

              {endpoint.tls?.enabled && (
                <Badge
                  color="green"
                  title="The service on the device uses HTTPS"
                >
                  <LockClosedIcon className="w-2.5 h-2.5" strokeWidth={2} />
                  TLS
                </Badge>
              )}

              {expired && (
                <Badge color="yellow">
                  <ExclamationCircleIcon
                    className="w-2.5 h-2.5"
                    strokeWidth={2}
                  />
                  Expired
                </Badge>
              )}

              <span className="text-2xs text-text-muted/60">
                {never
                  ? "Never expires"
                  : formatExpiration(endpoint.expires_in)}
                {" · "}
                {formatRelative(endpoint.created_at)}
              </span>
            </div>
          </div>
        </div>

        <div className="flex items-center shrink-0">
          <RestrictedAction permission="TunnelsDelete">
            <IconButton
              variant="danger"
              type="button"
              title="Delete"
              aria-label={`Delete web endpoint ${endpoint.full_address}`}
              onClick={onDelete}
            >
              <TrashIcon className="w-4 h-4" aria-hidden="true" />
            </IconButton>
          </RestrictedAction>
        </div>
      </div>
    </div>
  );
}

type WebEndpointsParams = {
  page: number;
  search: string;
};

const DEFAULTS: WebEndpointsParams = {
  page: 1,
  search: "",
};

function addressFilter(address: string): string {
  return toBase64Json([propertyFilter("address", "contains", address)]);
}

function WebEndpointsContent() {
  const sectionTitle = useNavSectionTitle("/web-endpoints");
  const {
    params,
    appliedSearch: searchTerm,
    setSearch,
    rows: webEndpoints,
    totalCount,
    isLoading,
    isPlaceholderData,
    error,
    pagination,
  } = usePagedList({
    defaults: DEFAULTS,
    query: ({ page, search }: WebEndpointsParams) =>
      paginatedQueryOptions(listWebEndpoints, listWebEndpointsQueryKey, {
        query: {
          page,
          per_page: PER_PAGE,
          ...(search ? { filter: addressFilter(search) } : {}),
        },
      }),
  });
  const invalidateEndpoints = useInvalidateByIds("listWebEndpoints");
  const deleteEndpointMutation = useMutation({
    ...deleteWebEndpointMutation(),
    onSuccess: invalidateEndpoints,
  });
  const deleteEndpoint = useRowAction({
    item: "web endpoint",
    run: (endpoint: Webendpoint) =>
      deleteEndpointMutation.mutateAsync({
        path: { address: endpoint.address },
      }),
  });
  const [modalOpen, setModalOpen] = useState(false);

  const openNew = () => {
    setModalOpen(true);
  };

  const closeModal = () => {
    setModalOpen(false);
  };

  const isSearching = searchTerm.length > 0;
  const settled = !isLoading && !isPlaceholderData && !error;
  const isTrulyEmpty = settled && !isSearching && totalCount === 0;
  const isNoResults = settled && isSearching && totalCount === 0;

  return (
    <>
      {(isLoading || isPlaceholderData) &&
      webEndpoints.length === 0 &&
      !isSearching ? (
        <PageLoader label="Loading web endpoints" />
      ) : isTrulyEmpty ? (
        <EmptyState
          icon={<GlobeAltIcon className="w-8 h-8" />}
          overline="HTTP Tunneling"
          title="Web Endpoints"
          description="Create unique URLs that tunnel HTTP traffic to services running on your devices."
          features={[
            {
              icon: <LinkIcon className="w-5 h-5" />,
              title: "Direct Access",
              description:
                "Each endpoint gets a unique URL that routes directly to a host and port on your device.",
            },
            {
              icon: <LockClosedIcon className="w-5 h-5" />,
              title: "Device-side TLS",
              description:
                "Connect to HTTPS services on your devices. The agent handles the TLS handshake locally.",
            },
            {
              icon: <ClockIcon className="w-5 h-5" />,
              title: "Auto-Expiring",
              description:
                "Endpoints expire automatically after a configurable TTL, or run indefinitely.",
            },
          ]}
          footnote="No VPN, no SSH port forwarding — just a URL."
        >
          <RestrictedAction permission="TunnelsCreate">
            <Button
              size="lg"
              onClick={openNew}
              icon={
                <PlusIcon
                  className="w-4 h-4"
                  strokeWidth={2}
                  aria-hidden="true"
                />
              }
            >
              Create your first endpoint
            </Button>
          </RestrictedAction>
        </EmptyState>
      ) : (
        <>
          <PageHeader
            icon={<GlobeAltIcon className="w-6 h-6" />}
            overline={sectionTitle}
            title="Web Endpoints"
            description="Unique URLs that tunnel HTTP traffic to services on your devices."
          >
            <RestrictedAction permission="TunnelsCreate">
              <Button
                onClick={openNew}
                icon={
                  <PlusIcon
                    className="w-4 h-4"
                    strokeWidth={2}
                    aria-hidden="true"
                  />
                }
              >
                New Endpoint
              </Button>
            </RestrictedAction>
          </PageHeader>

          <SearchField
            className="mb-4 animate-fade-in"
            value={params.search}
            onChange={setSearch}
            placeholder="Search by address..."
            aria-label="Search web endpoints by address"
          />

          <ApiErrorCallout error={error} />

          {isNoResults ? (
            <div
              className="py-12 text-center animate-fade-in"
              // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
              role="status"
              aria-live="polite"
            >
              <p className="text-sm text-text-muted">
                No endpoints matching &ldquo;
                {searchTerm}
                &rdquo;
              </p>
            </div>
          ) : (
            <>
              <ul
                className="space-y-2 animate-fade-in list-none p-0"
                aria-label="Web endpoints"
                aria-busy={isLoading || isPlaceholderData}
              >
                {webEndpoints.map((ep) => (
                  <li
                    key={ep.address}
                    className={cn(isPlaceholderData && SKELETON_HIDDEN_CLASS)}
                  >
                    {isPlaceholderData && (
                      <span
                        aria-hidden="true"
                        className="visible absolute inset-0 rounded-xl border border-border bg-surface animate-pulse"
                      />
                    )}
                    <EndpointCard
                      endpoint={ep}
                      onDelete={() => deleteEndpoint.open(ep)}
                    />
                  </li>
                ))}
              </ul>

              <Pagination {...pagination} itemLabel="endpoint" />
            </>
          )}
        </>
      )}

      <EndpointModal open={modalOpen} onClose={closeModal} />

      <ConfirmDialog
        open={!!deleteEndpoint.target}
        onClose={deleteEndpoint.close}
        onConfirm={deleteEndpoint.confirm}
        icon={<TrashIcon />}
        title="Delete web endpoint"
        description={
          <>
            The endpoint for{" "}
            <ObjectName>
              {deleteEndpoint.target?.device?.name ||
                deleteEndpoint.target?.device_uid}
            </ObjectName>{" "}
            stops serving traffic. This can't be undone.
          </>
        }
        confirmLabel="Delete endpoint"
        errorMessage={deleteEndpoint.error}
      />
    </>
  );
}

/**
 * The web endpoints page: the addresses that publish a device's local service, and the forms to
 * create and revoke them. A role that may not connect to devices gets an explanation instead, and
 * the list is never requested for it.
 */
export default function WebEndpoints() {
  const canList = useHasPermission("DeviceConnect");
  if (!canList) {
    return (
      <EmptyState
        icon={<GlobeAltIcon className="w-8 h-8" />}
        overline="HTTP Tunneling"
        title="Web Endpoints"
        description="An endpoint's address opens the device's service to whoever holds it, so only members who can connect to devices see this namespace's endpoints."
        accent="yellow"
      />
    );
  }

  return <WebEndpointsContent />;
}
