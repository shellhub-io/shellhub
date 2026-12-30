import {
  ShieldCheckIcon,
  CommandLineIcon,
  CheckIcon,
  ChevronDownIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import {
  Dropdown,
  IconButton,
  Button,
} from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState, useRef, KeyboardEvent, SubmitEvent } from "react";
import {
  updateAccessPolicyMutation,
  type AccessPolicy,
  type AccessPolicyRequest,
  type AccessPolicySubject,
} from "@/client";
import FormRootError from "@/components/common/fields/FormRootError";
import InputField from "@/components/common/fields/InputField";
import SourceIpInput from "@/components/common/fields/SourceIpInput";
import Modal from "@/components/common/Modal";
import ActionField from "@/components/policies/ActionField";
import DevicesField, {
  type DeviceChoice,
} from "@/components/policies/DevicesField";
import { PolicyLabel } from "@/components/policies/formParts";
import SubjectPicker from "@/components/policies/SubjectPicker";
import SwitchCard from "@/components/policies/SwitchCard";
import { useSubjectLabel } from "@/components/policies/useSubjectLabel";
import { useCreateAccessPolicy } from "@/hooks/useAccessPolicyRequests";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { NAME_MAX_LENGTH } from "@/utils/validation";

const ANY_LOGIN = ["*"];
function isAnyLogin(v: string[]): boolean {
  return v.length === 1 && v[0] === "*";
}

function LoginsInput({
  values,
  onChange,
}: {
  values: string[];
  onChange: (next: string[]) => void;
}) {
  const [draft, setDraft] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const any = isAnyLogin(values);

  const commit = (raw: string): boolean => {
    const token = raw.trim();
    setDraft("");
    if (!values.includes(token) && token) onChange([...values, token]);
    return !!token;
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      commit(draft);
      return;
    }

    if (e.key === "Backspace" && draft === "" && values.length > 0) {
      onChange(values.slice(0, -1));
    }
  };

  if (any) {
    return (
      <div className="flex items-center gap-2 min-h-[44px] px-3 py-2 bg-card border border-border rounded-lg">
        <span className="inline-flex items-center gap-1.5 px-2 py-0.5 text-xs rounded-md bg-primary/10 text-primary">
          <CommandLineIcon className="w-3.5 h-3.5" /> Any login
        </span>
        <button
          type="button"
          onClick={() => {
            onChange([]);
            requestAnimationFrame(() => inputRef.current?.focus());
          }}
          className="ml-auto text-xs text-primary hover:underline"
        >
          Restrict…
        </button>
      </div>
    );
  }

  return (
    <div className="flex flex-wrap gap-1.5 min-h-[42px] px-3 py-2 bg-card border border-border rounded-lg cursor-text transition-all focus-within:border-primary/50 focus-within:ring-1 focus-within:ring-primary/20">
      {values.map((v) => (
        <span
          key={v}
          className="inline-flex items-center gap-1 px-2 py-0.5 bg-primary/10 text-primary text-xs rounded-md font-medium"
        >
          {v}
          <IconButton
            size="sm"
            aria-label={`Remove ${v}`}
            onClick={(e) => {
              e.stopPropagation();
              const next = values.filter((x) => x !== v);
              onChange(next.length === 0 ? ANY_LOGIN : next);
            }}
          >
            <XMarkIcon className="w-3 h-3" strokeWidth={2} />
          </IconButton>
        </span>
      ))}
      <input
        ref={inputRef}
        type="text"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={handleKeyDown}
        onBlur={() => {
          const committed = commit(draft);
          if (!committed && values.length === 0) onChange(ANY_LOGIN);
        }}
        placeholder={
          values.length === 0
            ? "type a unix login + Enter (e.g. deploy, root)"
            : ""
        }
        className="flex-1 min-w-[120px] bg-transparent text-sm text-text-primary placeholder:text-text-secondary outline-none"
      />
    </div>
  );
}

const REAUTH_PERIODS: { value: number | null; label: string }[] = [
  { value: null, label: "Every session" },
  { value: 3600, label: "Every hour" },
  { value: 43200, label: "Every 12 hours" },
  { value: 86400, label: "Every 24 hours" },
  { value: 604800, label: "Every 7 days" },
];

function reauthPeriodLabel(value: number | null): string {
  return (
    REAUTH_PERIODS.find((p) => p.value === value)?.label ?? "Every session"
  );
}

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

const EVERYONE: AccessPolicySubject = { type: "all-members", value: "" };
const EVERY_DEVICE: DeviceChoice = { all: true, tags: [] };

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
  const invalidatePolicies = useInvalidateByIds("listAccessPolicies");
  const createPolicy = useCreateAccessPolicy();
  const updatePolicy = useMutation({
    ...updateAccessPolicyMutation(),
    onSuccess: invalidatePolicies,
  });
  const isEdit = !!editPolicy;

  const [name, setName] = useState("");
  const [action, setAction] = useState<"allow" | "deny">("allow");
  const [subject, setSubject] = useState<AccessPolicySubject>(EVERYONE);
  const [devices, setDevices] = useState<DeviceChoice>(EVERY_DEVICE);
  const [logins, setLogins] = useState<string[]>(ANY_LOGIN);
  const [sourceIP, setSourceIP] = useState<string[]>([]);
  const [sourceIpDraftError, setSourceIpDraftError] = useState(false);
  const [fieldsKey, setFieldsKey] = useState(0);
  const [requireReauth, setRequireReauth] = useState(false);
  const [reauthPeriod, setReauthPeriod] = useState<number | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useResetOnOpen(open, () => {
    setName(editPolicy?.name ?? "");
    setAction(editPolicy?.action ?? "allow");
    setSubject(editPolicy?.subject ?? EVERYONE);
    setDevices(
      editPolicy
        ? {
            all: editPolicy.filter.all,
            tags: editPolicy.filter.tags.map((t) => t.name),
          }
        : EVERY_DEVICE,
    );
    setLogins(editPolicy?.logins ?? ANY_LOGIN);
    setSourceIP(editPolicy?.source_ip ?? []);
    setSourceIpDraftError(false);
    setFieldsKey((k) => k + 1);
    setRequireReauth(editPolicy?.require_reauth ?? false);
    setReauthPeriod(editPolicy?.reauth_period ?? null);
    setSubmitting(false);
    setError(null);
  });

  const buildFilter = (): AccessPolicyRequest["filter"] =>
    devices.all ? { all: true } : { tags: devices.tags };
  const reauthApplies = subject.type !== "api-key";
  const confirmDisabled =
    !name.trim() ||
    (!devices.all && devices.tags.length === 0) ||
    logins.length === 0 ||
    sourceIpDraftError;

  const subjectLabel = useSubjectLabel();
  const deviceLabel = (): string => {
    if (devices.all) return "all devices";
    return devices.tags.length
      ? `devices tagged ${devices.tags.join(", ")}`
      : "devices";
  };
  const loginLabel = (): string =>
    isAnyLogin(logins) ? "any login (incl. root)" : logins.join(", ");

  const isBroad =
    action === "allow" &&
    subject.type === "all-members" &&
    isAnyLogin(logins) &&
    devices.all;

  const handleSubmit = async (e?: SubmitEvent) => {
    e?.preventDefault();
    if (confirmDisabled) return;
    setError(null);
    setSubmitting(true);
    const body: AccessPolicyRequest = {
      name: name.trim(),
      action,
      subject,
      filter: buildFilter(),
      logins,
      source_ip: sourceIP,
      require_reauth: reauthApplies && requireReauth,
      reauth_period: reauthApplies && requireReauth ? reauthPeriod : null,
    };
    try {
      if (isEdit && editPolicy) {
        await updatePolicy.mutateAsync({ path: { id: editPolicy.id }, body });
      } else {
        await createPolicy.mutateAsync({ body });
      }
      onClose();
    } catch (err: unknown) {
      setError(
        err instanceof Error
          ? err.message
          : `Failed to ${isEdit ? "update" : "create"} access policy`,
      );
    } finally {
      setSubmitting(false);
    }
  };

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

        <ActionField value={action} onChange={setAction} />

        <SubjectPicker
          value={{
            type: subject.type,
            values: subject.value ? [subject.value] : [],
          }}
          onChange={({ type, values: [value = ""] }) =>
            setSubject({ type, value })
          }
        />

        <DevicesField
          key={fieldsKey}
          value={devices}
          onChange={setDevices}
          noun="devices"
          hint="Which devices the subject can reach."
        />

        <div>
          <PolicyLabel hint="Which unix logins are allowed on those devices.">
            Logins
          </PolicyLabel>
          <LoginsInput values={logins} onChange={setLogins} />
        </div>

        <SourceIpInput
          key={`ip-${fieldsKey}`}
          id="access-policy-source-ip"
          label="Source IP"
          hint="Only connections from these IPs or ranges."
          values={sourceIP}
          onChange={setSourceIP}
          onDraftError={setSourceIpDraftError}
        />

        {reauthApplies && (
          <SwitchCard
            icon={<ShieldCheckIcon strokeWidth={2} />}
            label="Require re-authentication"
            description="Even with a known key, the user must re-authenticate before the login goes through."
            checked={requireReauth}
            onChange={setRequireReauth}
          >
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
          </SwitchCard>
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
                <b className="text-text-primary">Denies</b>{" "}
                {subjectLabel(subject)} from reaching{" "}
                <b className="text-text-primary">{deviceLabel()}</b>. Evaluated
                before allows.
              </>
            ) : (
              <>
                Lets{" "}
                <b className="text-text-primary">{subjectLabel(subject)}</b>{" "}
                reach <b className="text-text-primary">{deviceLabel()}</b> as{" "}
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
