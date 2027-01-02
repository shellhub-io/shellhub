import {
  CheckCircleIcon,
  ExclamationTriangleIcon,
  GlobeAltIcon,
  IdentificationIcon,
  KeyIcon,
  NoSymbolIcon,
  TagIcon,
  UserIcon,
  UsersIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import type { ReactNode } from "react";
import type { AccessPolicy } from "@/client";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { usePrincipalName } from "@/hooks/usePrincipalName";
import { CHIP_ICON } from "./policyStyles";
import { roleSubjectCount } from "./subjects";

type PolicyFacts = Pick<AccessPolicy, "subject" | "subject_matches"> &
  Partial<Pick<AccessPolicy, "action">>;

const CHIP_TONE = {
  neutral: "bg-card text-text-secondary border border-border",
  primary: "bg-primary/10 text-primary",
  cyan: "bg-accent-cyan/10 text-accent-cyan",
  green: "bg-accent-green/10 text-accent-green",
  red: "bg-accent-red/10 text-accent-red",
  yellow: "bg-accent-yellow/10 text-accent-yellow",
} as const;

/**
 * A small labelled fact in a policy table, in the tone of what it says.
 */
export function PolicyChip({
  icon,
  tone = "neutral",
  mono,
  title,
  children,
}: {
  icon?: ReactNode;
  tone?: keyof typeof CHIP_TONE;
  mono?: boolean;
  title?: string;
  children: ReactNode;
}) {
  return (
    <span
      title={title}
      className={cn(
        "inline-flex items-center gap-1.5 px-2 py-1 rounded-md text-xs font-medium whitespace-nowrap",
        CHIP_TONE[tone],
        mono && "font-mono",
      )}
    >
      {icon}
      {children}
    </span>
  );
}

/**
 * Who a policy names. It turns red when nobody the subject names can connect, and falls back to a
 * shortened ID for a member or an API key it does not find. With allowsEmptyRole, a role nobody has yet
 * is shown as any other, for policies every namespace starts with.
 */
export function SubjectChip({
  policy,
  allowsEmptyRole = false,
}: {
  policy: PolicyFacts;
  allowsEmptyRole?: boolean;
}) {
  const { namespace } = useCurrentNamespace();
  const principalName = usePrincipalName();
  const members = namespace?.members ?? [];

  const { type, value } = policy.subject;

  if (!policy.subject_matches && !(allowsEmptyRole && type === "role")) {
    return (
      <PolicyChip
        tone="red"
        icon={<ExclamationTriangleIcon className={CHIP_ICON} strokeWidth={2} />}
        title={
          policy.action === "deny"
            ? "Nobody this subject names can connect, so the rule blocks nobody."
            : "Nobody this subject names can connect, so the rule grants nothing."
        }
      >
        {type === "all-members" ? "All members" : value}
      </PolicyChip>
    );
  }

  if (type === "all-members") {
    return (
      <PolicyChip icon={<UsersIcon className={CHIP_ICON} strokeWidth={2} />}>
        All members
      </PolicyChip>
    );
  }
  if (type === "role") {
    const n = roleSubjectCount({ role: value, members });
    return (
      <PolicyChip
        icon={<IdentificationIcon className={CHIP_ICON} strokeWidth={2} />}
        title={n === 0 ? "Nobody has this role yet" : undefined}
      >
        {value}
        {n > 0 && (
          <span className="text-text-muted font-normal ml-0.5">· {n}</span>
        )}
      </PolicyChip>
    );
  }

  const name = principalName({ kind: type, id: value });

  if (type === "api-key") {
    return (
      <PolicyChip
        tone="primary"
        icon={<KeyIcon className={CHIP_ICON} strokeWidth={2} />}
        title={name ? undefined : value}
      >
        {name ?? `${value.slice(0, 12)}…`}
      </PolicyChip>
    );
  }

  return (
    <PolicyChip
      icon={<UserIcon className={CHIP_ICON} strokeWidth={2} />}
      mono={!name}
      title={name ? undefined : value}
    >
      {name ?? `${value.slice(0, 12)}…`}
    </PolicyChip>
  );
}

/**
 * The action of a policy, green for allow and red for deny.
 */
export function ActionChip({ action }: { action: AccessPolicy["action"] }) {
  if (action === "deny") {
    return (
      <PolicyChip
        tone="red"
        icon={<NoSymbolIcon className={CHIP_ICON} strokeWidth={2} />}
      >
        Deny
      </PolicyChip>
    );
  }
  return (
    <PolicyChip
      tone="green"
      icon={<CheckCircleIcon className={CHIP_ICON} strokeWidth={2} />}
    >
      Allow
    </PolicyChip>
  );
}

/**
 * Which devices a policy is about, two of its tags at most and how many more. noun is what the table
 * calls them, in the plural.
 */
export function DevicesChips({
  filter,
  noun,
}: {
  filter: AccessPolicy["filter"];
  noun: "devices" | "hosts";
}) {
  if (filter.all) {
    return (
      <PolicyChip icon={<GlobeAltIcon className={CHIP_ICON} strokeWidth={2} />}>
        All {noun}
      </PolicyChip>
    );
  }
  if (filter.tags.length === 0) return <PolicyChip>No {noun}</PolicyChip>;

  const rest = filter.tags.slice(2);
  return (
    <span className="inline-flex items-center gap-1.5 flex-wrap">
      {filter.tags.slice(0, 2).map((tag) => (
        <PolicyChip
          key={tag.name}
          tone="primary"
          mono
          icon={<TagIcon className={CHIP_ICON} strokeWidth={2} />}
        >
          {tag.name}
        </PolicyChip>
      ))}
      {rest.length > 0 && (
        <PolicyChip title={rest.map((t) => t.name).join(", ")}>
          +{rest.length}
        </PolicyChip>
      )}
    </span>
  );
}
