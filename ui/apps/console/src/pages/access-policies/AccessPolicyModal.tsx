import {
  UsersIcon,
  UserIcon,
  KeyIcon,
  ShieldCheckIcon,
  TagIcon,
  CheckIcon,
  ChevronDownIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import {
  DevicesIcon,
  Dropdown,
  Button,
} from "@shellhub/design-system/primitives";
import { useState, type ReactNode } from "react";
import type { AccessPolicy } from "@/client";
import FormRootError from "@/components/common/fields/FormRootError";
import InputField from "@/components/common/fields/InputField";
import SourceIpInput from "@/components/common/fields/SourceIpInput";
import Modal from "@/components/common/Modal";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { LABEL, LABEL_BASE } from "@/utils/styles";
import { NAME_MAX_LENGTH } from "@/utils/validation";
import LoginsInput from "./LoginsInput";
import { POLICY_SUBJECT_ROLES } from "./subjectCount";
import {
  isAnyLogin,
  MAX_POLICY_TAGS,
  REAUTH_PERIODS,
  reauthPeriodLabel,
  usePolicyForm,
  type FilterOption,
} from "./usePolicyForm";

function Label({ children, hint }: { children: ReactNode; hint?: string }) {
  if (!hint) {
    return <span className={LABEL}>{children}</span>;
  }

  return (
    <span className="block mb-1.5">
      <span className={LABEL_BASE}>{children}</span>
      <span className="block mt-1 text-xs font-normal normal-case tracking-normal text-text-muted">
        {hint}
      </span>
    </span>
  );
}

function PickerBox({
  trigger,
  children,
}: {
  trigger: ReactNode;
  children: (close: () => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);

  return (
    <Dropdown mode="content" open={open} onOpenChange={setOpen}>
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            "w-full min-h-[44px] flex flex-wrap items-center gap-1.5 px-3 py-2 bg-card border rounded-lg text-left transition-colors",
            open
              ? "border-primary/60"
              : "border-border hover:border-border-light",
          )}
        >
          {trigger}
          <ChevronDownIcon
            className="w-4 h-4 text-text-muted ml-auto shrink-0"
            strokeWidth={2}
          />
        </button>
      </Dropdown.Trigger>

      <Dropdown.Panel className="w-[var(--reference-width)] bg-card border border-border-light rounded-xl shadow-2xl overflow-hidden">
        {children(() => setOpen(false))}
      </Dropdown.Panel>
    </Dropdown>
  );
}

function Row({
  icon,
  label,
  sub,
  meta,
  selected,
  onClick,
}: {
  icon: ReactNode;
  label: ReactNode;
  sub?: string;
  meta?: ReactNode;
  selected: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={cn(
        "w-full flex items-center gap-2.5 px-2 py-2 rounded-lg text-left transition-colors",
        selected ? "bg-primary/10" : "hover:bg-primary/10",
      )}
    >
      <span className="grid place-items-center w-6 h-6 rounded-md bg-card text-text-secondary shrink-0">
        {icon}
      </span>
      <span className="min-w-0">
        <span className="block text-sm text-text-primary truncate">
          {label}
        </span>
        {sub && (
          <span className="block text-xs text-text-muted truncate">{sub}</span>
        )}
      </span>
      {meta && (
        <span className="ml-auto text-xs text-text-muted flex items-center gap-1.5">
          {meta}
        </span>
      )}
      <CheckIcon
        className={cn(
          "w-4 h-4 text-primary shrink-0",
          selected ? "opacity-100" : "opacity-0",
          meta ? "" : "ml-auto",
        )}
        strokeWidth={2.5}
      />
    </button>
  );
}

const TABBTN = (on: boolean) =>
  cn(
    "px-2.5 py-1.5 text-xs rounded-md border font-medium transition-colors",
    on
      ? "bg-primary/12 text-primary border-primary/30"
      : "bg-transparent text-text-secondary border-transparent hover:text-text-primary",
  );

function PeriodSelect({
  value,
  onChange,
}: {
  value: number | null;
  onChange: (value: number | null) => void;
}) {
  const [open, setOpen] = useState(false);

  return (
    <Dropdown
      placement="bottom-end"
      open={open}
      onOpenChange={(next) => setOpen(next)}
    >
      <Dropdown.Trigger>
        <button
          type="button"
          className={cn(
            "w-36 flex items-center justify-between h-8 pl-3 pr-2 text-xs font-medium rounded-lg bg-card border text-text-primary transition-colors",
            open
              ? "border-primary/60"
              : "border-border hover:border-border-light",
          )}
        >
          {reauthPeriodLabel(value)}
          <ChevronDownIcon
            className="w-3.5 h-3.5 text-text-muted"
            strokeWidth={2}
          />
        </button>
      </Dropdown.Trigger>

      <Dropdown.Panel className="w-40 bg-card border-border-light p-1">
        {REAUTH_PERIODS.map((p) => (
          <Dropdown.Item
            key={String(p.value)}
            label={p.label}
            onSelect={() => onChange(p.value)}
            className={cn(
              "gap-2",
              p.value === value && "bg-primary/10 text-text-primary",
            )}
          >
            <CheckIcon
              className={cn(
                "w-3.5 h-3.5 text-primary shrink-0",
                p.value === value ? "opacity-100" : "opacity-0",
              )}
              strokeWidth={2.5}
            />
            {p.label}
          </Dropdown.Item>
        ))}
      </Dropdown.Panel>
    </Dropdown>
  );
}

function Pill({
  icon,
  children,
  count,
}: {
  icon: ReactNode;
  children: ReactNode;
  count?: number;
}) {
  return (
    <span className="inline-flex items-center gap-1.5 px-2 py-0.5 text-xs rounded-md font-medium bg-primary/10 text-primary">
      {icon}
      {children}
      {count !== undefined && <span className="text-text-muted">{count}</span>}
    </span>
  );
}

/**
 * Creates or edits an access policy. Given editPolicy it edits that one, otherwise it creates —
 * the two are the same form because the fields are identical and would otherwise drift.
 */
function AccessPolicyModal({
  open,
  editPolicy,
  onClose,
}: {
  open: boolean;
  editPolicy: AccessPolicy | null;
  onClose: () => void;
}) {
  const {
    name,
    setName,
    action,
    setAction,
    subjectType,
    setSubjectType,
    roleValue,
    setRoleValue,
    userValue,
    setUserValue,
    apiKeyValue,
    setApiKeyValue,
    filterOption,
    setFilterOption,
    selectedTags,
    setSelectedTags,
    logins,
    setLogins,
    sourceIP,
    setSourceIP,
    sourceIpKey,
    requireReauth,
    setRequireReauth,
    reauthPeriod,
    setReauthPeriod,
    setSourceIpDraftError,
    submitting,
    error,
    isEdit,
    members,
    apiKeys,
    allTags,
    roleSubjectCount,
    reauthApplies,
    confirmDisabled,
    isBroad,
    handleSubmit,
  } = usePolicyForm({ open, editPolicy, onSaved: onClose });

  const [whoTab, setWhoTab] = useState<"role" | "user" | "api-key">("role");
  const [devTab, setDevTab] = useState<FilterOption>("all");

  useResetOnOpen(open, () => {
    const type = editPolicy?.subject.type ?? "all-members";
    setWhoTab(type === "all-members" ? "role" : type);
    setDevTab(!editPolicy || editPolicy.filter.all ? "all" : "tags");
  });

  const memberById = (id: string) => members.find((m) => m.id === id);
  const apiKeyById = (id: string) => apiKeys.find((k) => k.id === id);

  const subjectLabel = (): string => {
    if (subjectType === "role") return `the ${roleValue} role`;
    if (subjectType === "user")
      return memberById(userValue)?.email ?? "a member";
    if (subjectType === "api-key")
      return apiKeyById(apiKeyValue)?.name ?? "an API key";
    return "all members";
  };
  const deviceLabel = (): string => {
    if (filterOption === "tags")
      return selectedTags.length
        ? `devices tagged ${selectedTags.join(", ")}`
        : "devices";
    return "all devices";
  };
  const loginLabel = (): string =>
    isAnyLogin(logins) ? "any login (incl. root)" : logins.join(", ");

  const whoTrigger =
    subjectType === "all-members" ? (
      <Pill icon={<UsersIcon className="w-3.5 h-3.5" />}>All members</Pill>
    ) : subjectType === "role" ? (
      <Pill
        icon={<ShieldCheckIcon className="w-3.5 h-3.5" />}
        count={roleSubjectCount(roleValue)}
      >
        {roleValue}
      </Pill>
    ) : subjectType === "api-key" ? (
      <Pill icon={<KeyIcon className="w-3.5 h-3.5" />}>
        {apiKeyById(apiKeyValue)?.name ?? "select…"}
      </Pill>
    ) : userValue ? (
      <Pill icon={<UserIcon className="w-3.5 h-3.5" />}>
        {memberById(userValue)?.email}
      </Pill>
    ) : (
      <span className="text-sm text-text-muted">
        Select a role, member, or API key…
      </span>
    );

  const devTrigger =
    filterOption === "all" ? (
      <Pill icon={<DevicesIcon className="w-3.5 h-3.5" />}>All devices</Pill>
    ) : selectedTags.length ? (
      <>
        {selectedTags.map((t) => (
          <Pill key={t} icon={<TagIcon className="w-3.5 h-3.5" />}>
            {t}
          </Pill>
        ))}
      </>
    ) : (
      <span className="text-sm text-text-muted">Pick tags…</span>
    );

  return (
    <Modal
      size="lg"
      open={open}
      onClose={onClose}
      icon={<ShieldCheckIcon />}
      title={isEdit ? "Edit access policy" : "New access policy"}
      description="Choose who can connect to which devices, and as which users."
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="submit"
            onClick={() => void handleSubmit()}
            disabled={confirmDisabled}
            loading={submitting}
          >
            {submitting
              ? "Saving..."
              : isEdit
                ? "Save Changes"
                : "Create Policy"}
          </Button>
        </>
      }
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-5">
        <InputField
          id="access-policy-name"
          label="Name"
          value={name}
          onChange={setName}
          maxLength={NAME_MAX_LENGTH}
          placeholder="e.g. Operators to prod"
        />

        <div>
          <Label hint="Allow grants the access below; deny blocks it and wins over any allow.">
            Action
          </Label>
          <fieldset
            aria-label="Policy action"
            className="min-w-0 inline-flex bg-card border border-border rounded-lg p-0.5 gap-0.5"
          >
            {(["allow", "deny"] as const).map((e) => (
              <button
                key={e}
                type="button"
                aria-pressed={action === e}
                onClick={() => setAction(e)}
                className={cn(
                  "flex items-center justify-center gap-2 px-4 py-1.5 rounded-md text-sm font-medium transition-colors",
                  action === e
                    ? e === "allow"
                      ? "bg-accent-green/15 text-accent-green"
                      : "bg-accent-red/15 text-accent-red"
                    : "text-text-secondary hover:text-text-primary",
                )}
              >
                <span
                  className={cn(
                    "w-1.5 h-1.5 rounded-full",
                    action === e ? "bg-current" : "bg-text-muted",
                  )}
                />
                {e === "allow" ? "Allow" : "Deny"}
              </button>
            ))}
          </fieldset>
          {action === "deny" && (
            <p className="mt-1.5 text-xs text-accent-red flex items-center gap-1.5">
              <ShieldCheckIcon className="w-3.5 h-3.5" strokeWidth={2} />
              Deny wins — evaluated before every allow.
            </p>
          )}
        </div>

        <div>
          <Label hint="Who the policy applies to.">Subject</Label>
          <PickerBox trigger={whoTrigger}>
            {(close) => (
              <div className="p-2">
                <Row
                  icon={<UsersIcon className="w-4 h-4" />}
                  label="All members"
                  meta={<span className="text-text-muted">everyone</span>}
                  selected={subjectType === "all-members"}
                  onClick={() => {
                    setSubjectType("all-members");
                    close();
                  }}
                />
                <div className="flex gap-1 px-1 py-2">
                  <button
                    type="button"
                    className={TABBTN(whoTab === "role")}
                    onClick={() => setWhoTab("role")}
                  >
                    Roles
                  </button>
                  <button
                    type="button"
                    className={TABBTN(whoTab === "user")}
                    onClick={() => setWhoTab("user")}
                  >
                    Members
                  </button>
                  <button
                    type="button"
                    className={TABBTN(whoTab === "api-key")}
                    onClick={() => setWhoTab("api-key")}
                  >
                    API keys
                  </button>
                </div>
                <div className="max-h-56 overflow-y-auto">
                  {whoTab === "role" &&
                    POLICY_SUBJECT_ROLES.map((role) => (
                      <Row
                        key={role}
                        icon={<ShieldCheckIcon className="w-4 h-4" />}
                        label={role}
                        meta={
                          <>
                            <UsersIcon className="w-3.5 h-3.5" />{" "}
                            {roleSubjectCount(role)}
                          </>
                        }
                        selected={subjectType === "role" && roleValue === role}
                        onClick={() => {
                          setSubjectType("role");
                          setRoleValue(role);
                          close();
                        }}
                      />
                    ))}
                  {whoTab === "user" &&
                    members.map((m) => (
                      <Row
                        key={m.id}
                        icon={<UserIcon className="w-4 h-4" />}
                        label={m.email}
                        selected={subjectType === "user" && userValue === m.id}
                        onClick={() => {
                          setSubjectType("user");
                          setUserValue(m.id);
                          close();
                        }}
                      />
                    ))}
                  {whoTab === "api-key" &&
                    (apiKeys.length ? (
                      apiKeys.map((key) => (
                        <Row
                          key={key.id}
                          icon={<KeyIcon className="w-4 h-4" />}
                          label={key.name}
                          sub="API key"
                          selected={
                            subjectType === "api-key" && apiKeyValue === key.id
                          }
                          onClick={() => {
                            setSubjectType("api-key");
                            setApiKeyValue(key.id);
                            close();
                          }}
                        />
                      ))
                    ) : (
                      <p className="px-2 py-3 text-xs text-text-muted">
                        No API keys yet.
                      </p>
                    ))}
                </div>
              </div>
            )}
          </PickerBox>
        </div>

        <div>
          <Label hint="Which devices the subject can reach.">Devices</Label>
          <PickerBox trigger={devTrigger}>
            {(close) => (
              <div className="p-2">
                <div className="flex gap-1 px-1 pb-2">
                  {(["all", "tags"] as const).map((o) => (
                    <button
                      key={o}
                      type="button"
                      className={TABBTN(devTab === o)}
                      onClick={() => setDevTab(o)}
                    >
                      {o === "all" ? "All" : "Tags"}
                    </button>
                  ))}
                </div>
                {devTab === "all" && (
                  <Row
                    icon={<DevicesIcon className="w-4 h-4" />}
                    label="All devices"
                    meta={<span className="text-text-muted">every device</span>}
                    selected={filterOption === "all"}
                    onClick={() => {
                      setFilterOption("all");
                      close();
                    }}
                  />
                )}
                {devTab === "tags" && (
                  <div className="max-h-56 overflow-y-auto">
                    {allTags.length ? (
                      allTags.map((t) => (
                        <Row
                          key={t}
                          icon={<TagIcon className="w-4 h-4" />}
                          label={<span className="font-mono">{t}</span>}
                          selected={
                            filterOption === "tags" && selectedTags.includes(t)
                          }
                          onClick={() => {
                            setFilterOption("tags");
                            setSelectedTags((prev) =>
                              prev.includes(t)
                                ? prev.filter((x) => x !== t)
                                : prev.length < MAX_POLICY_TAGS
                                  ? [...prev, t]
                                  : prev,
                            );
                          }}
                        />
                      ))
                    ) : (
                      <p className="px-2 py-3 text-xs text-text-muted">
                        No tags in this namespace.
                      </p>
                    )}
                    <p className="px-2 pt-1 text-2xs text-text-muted">
                      Up to 3 tags · any match.
                    </p>
                  </div>
                )}
              </div>
            )}
          </PickerBox>
        </div>

        <div>
          <Label hint="Which unix logins are allowed on those devices.">
            Logins
          </Label>
          <LoginsInput values={logins} onChange={setLogins} />
        </div>

        <SourceIpInput
          key={sourceIpKey}
          id="access-policy-source-ip"
          label="Source IP"
          hint="Only connections from these IPs or ranges."
          values={sourceIP}
          onChange={setSourceIP}
          onDraftError={setSourceIpDraftError}
        />

        {reauthApplies && (
          <div
            className={cn(
              "border rounded-xl transition-colors",
              requireReauth
                ? "border-primary/40 bg-primary/[0.06]"
                : "border-border bg-card",
            )}
          >
            <button
              type="button"
              onClick={() => setRequireReauth((v) => !v)}
              className="w-full flex items-center gap-3 px-3.5 py-3 text-left"
            >
              <span
                className={cn(
                  "grid place-items-center w-8 h-8 rounded-lg bg-surface shrink-0",
                  requireReauth ? "text-primary" : "text-text-secondary",
                )}
              >
                <ShieldCheckIcon className="w-4 h-4" strokeWidth={2} />
              </span>
              <span className="min-w-0">
                <span className="block text-sm font-semibold text-text-primary">
                  Require re-authentication
                </span>
                <span className="block text-xs text-text-muted">
                  Even with a known key, the user must re-authenticate before
                  the login goes through.
                </span>
              </span>
              <span
                className={cn(
                  "relative ml-auto inline-flex h-5 w-9 items-center rounded-full transition-colors shrink-0",
                  requireReauth ? "bg-primary" : "bg-border-light",
                )}
              >
                <span
                  className={cn(
                    "inline-block h-4 w-4 transform rounded-full bg-white transition-transform",
                    requireReauth ? "translate-x-4" : "translate-x-0.5",
                  )}
                />
              </span>
            </button>

            {requireReauth && (
              <div className="flex items-center justify-between gap-3 px-3.5 py-3 border-t border-primary/20">
                <span className="min-w-0">
                  <span className="block text-sm font-medium text-text-primary">
                    Frequency
                  </span>
                  <span className="block text-xs text-text-muted">
                    {reauthPeriod
                      ? "One re-authentication covers this window, for every login with that key."
                      : "Re-authenticates on every login."}
                  </span>
                </span>
                <PeriodSelect value={reauthPeriod} onChange={setReauthPeriod} />
              </div>
            )}
          </div>
        )}

        <div className="flex gap-2.5 px-3.5 py-3 rounded-xl border border-border bg-card text-sm leading-relaxed">
          <CheckIcon
            className={cn(
              "w-4 h-4 shrink-0 mt-0.5",
              action === "deny" ? "text-accent-red" : "text-accent-green",
            )}
            strokeWidth={2.5}
          />
          <p className="text-text-secondary">
            {action === "deny" ? (
              <>
                <b className="text-text-primary">Denies</b> {subjectLabel()}{" "}
                from reaching{" "}
                <b className="text-text-primary">{deviceLabel()}</b>. Evaluated
                before allows.
              </>
            ) : (
              <>
                Lets <b className="text-text-primary">{subjectLabel()}</b> SSH
                into <b className="text-text-primary">{deviceLabel()}</b> as{" "}
                {loginLabel()}
                {sourceIP.length > 0 &&
                  `, from ${sourceIP.length} network${sourceIP.length > 1 ? "s" : ""}`}
                {reauthApplies &&
                  requireReauth &&
                  `, re-authenticating ${reauthPeriodLabel(reauthPeriod).toLowerCase()}`}
                .{isBroad && " This is the broadest grant possible."}
              </>
            )}
          </p>
        </div>

        <FormRootError message={error} />
      </form>
    </Modal>
  );
}

export default AccessPolicyModal;
