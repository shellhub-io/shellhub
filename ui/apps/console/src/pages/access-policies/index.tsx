import {
  ShieldCheckIcon,
  PlusIcon,
  TagIcon,
  UsersIcon,
  UserIcon,
  KeyIcon,
  GlobeAltIcon,
  CommandLineIcon,
  PencilSquareIcon,
  TrashIcon,
  EllipsisVerticalIcon,
  IdentificationIcon,
  ExclamationTriangleIcon,
  CheckCircleIcon,
  NoSymbolIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import {
  Button,
  Dropdown,
  IconButton,
} from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import { deleteAccessPolicyMutation, type AccessPolicy } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyState from "@/components/common/EmptyState";
import SearchField from "@/components/common/fields/SearchField";
import ObjectName from "@/components/common/ObjectName";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import PolicyList from "@/components/friendly/PolicyList";
import PolicyTable from "@/components/friendly/PolicyTable";
import { policyWords } from "@/components/friendly/policyWords";
import RowActions from "@/components/friendly/RowActions";
import { useNavSectionTitle } from "@/components/layout/navSections";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useApiKeys } from "@/hooks/useApiKeyRequests";
import { useEditModal } from "@/hooks/useEditModal";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useRowAction } from "@/hooks/useRowAction";
import { useFriendly } from "@/stores/interfaceStore";
import { formatRelative } from "@/utils/date";
import AccessPolicyModal from "./AccessPolicyModal";
import { roleSubjectCount as countRoleSubject } from "./subjectCount";

const CHIP_TONE = {
  neutral: "bg-card text-text-secondary border border-border",
  primary: "bg-primary/10 text-primary",
  cyan: "bg-accent-cyan/10 text-accent-cyan",
  green: "bg-accent-green/10 text-accent-green",
  red: "bg-accent-red/10 text-accent-red",
} as const;

const CHIP_ICON = "w-3 h-3 shrink-0";

function Chip({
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
        "inline-flex items-center gap-1.5 px-2 py-1 rounded-md text-xs font-medium",
        CHIP_TONE[tone],
        mono && "font-mono",
      )}
    >
      {icon}
      {children}
    </span>
  );
}

function SubjectCell({
  policy,
  memberEmail,
  apiKeyName,
  roleSubjectCount,
}: {
  policy: AccessPolicy;
  memberEmail: (id: string) => string | undefined;
  apiKeyName: (id: string) => string | undefined;
  roleSubjectCount: (role: string) => number;
}) {
  const { type, value } = policy.subject;

  if (!policy.subject_matches) {
    return (
      <Chip
        tone="red"
        icon={<ExclamationTriangleIcon className={CHIP_ICON} strokeWidth={2} />}
        title={
          policy.action === "deny"
            ? "Nobody this subject names can connect, so the rule blocks nobody."
            : "Nobody this subject names can connect, so the rule grants nothing."
        }
      >
        {type === "all-members" ? "All members" : value}
      </Chip>
    );
  }

  if (type === "all-members") {
    return (
      <Chip icon={<UsersIcon className={CHIP_ICON} strokeWidth={2} />}>
        All members
      </Chip>
    );
  }
  if (type === "role") {
    const n = roleSubjectCount(value);
    return (
      <Chip icon={<IdentificationIcon className={CHIP_ICON} strokeWidth={2} />}>
        {value}
        {n > 0 && (
          <span className="text-text-muted font-normal ml-0.5">· {n}</span>
        )}
      </Chip>
    );
  }
  if (type === "api-key") {
    return (
      <Chip
        tone="primary"
        icon={<KeyIcon className={CHIP_ICON} strokeWidth={2} />}
        title={apiKeyName(value) ? undefined : value}
      >
        {apiKeyName(value) ?? `${value.slice(0, 12)}…`}
      </Chip>
    );
  }

  const email = memberEmail(value);
  return (
    <Chip
      icon={<UserIcon className={CHIP_ICON} strokeWidth={2} />}
      mono={!email}
      title={email ? undefined : value}
    >
      {email ?? `${value.slice(0, 12)}…`}
    </Chip>
  );
}

function DevicesCell({ policy }: { policy: AccessPolicy }) {
  if (policy.filter.all) {
    return (
      <Chip icon={<GlobeAltIcon className={CHIP_ICON} strokeWidth={2} />}>
        All devices
      </Chip>
    );
  }
  if (policy.filter.tags.length > 0) {
    const tags = policy.filter.tags;
    const shown = tags.slice(0, 2);
    const rest = tags.slice(2);
    return (
      <span className="inline-flex items-center gap-1.5 flex-wrap">
        {shown.map((tag) => (
          <Chip
            key={tag.name}
            tone="primary"
            mono
            icon={<TagIcon className={CHIP_ICON} strokeWidth={2} />}
          >
            {tag.name}
          </Chip>
        ))}
        {rest.length > 0 && (
          <Chip title={rest.map((t) => t.name).join(", ")}>+{rest.length}</Chip>
        )}
      </span>
    );
  }
  return <Chip>No devices</Chip>;
}

function LoginsCell({ policy }: { policy: AccessPolicy }) {
  const isAny = policy.logins.length === 1 && policy.logins[0] === "*";
  if (isAny) {
    return (
      <Chip icon={<CommandLineIcon className={CHIP_ICON} strokeWidth={2} />}>
        Any login
      </Chip>
    );
  }
  return (
    <span className="inline-flex items-center gap-1.5 flex-wrap">
      {policy.logins.map((login) => (
        <Chip key={login} tone="cyan" mono>
          {login}
        </Chip>
      ))}
    </span>
  );
}

function ActionCell({ policy }: { policy: AccessPolicy }) {
  if (policy.action === "deny") {
    return (
      <Chip
        tone="red"
        icon={<NoSymbolIcon className={CHIP_ICON} strokeWidth={2} />}
      >
        Deny
      </Chip>
    );
  }
  return (
    <Chip
      tone="green"
      icon={<CheckCircleIcon className={CHIP_ICON} strokeWidth={2} />}
    >
      Allow
    </Chip>
  );
}

/**
 * The access policies page: who may reach which devices, as what. This replaces the key ACL and
 * firewall pages in new namespaces. The friendly interface tells each policy as a sentence, broken
 * into columns where there is room for them, and creates and edits them on a page of their own instead of in the modal.
 */
export default function AccessPolicies() {
  const friendly = useFriendly();
  const FriendlyPolicies = useIsDesktop() ? PolicyTable : PolicyList;
  const sectionTitle = useNavSectionTitle("/access-policies");
  const { policies, isLoading, error } = useAccessPolicies();
  const { namespace: ns } = useCurrentNamespace();
  const isNewNamespace = useNamespaceLegacy() !== true;

  const apiKeys = useApiKeys();
  const members = ns?.members ?? [];
  const memberEmail = (id: string) => members.find((m) => m.id === id)?.email;
  const apiKeyName = (id: string) => apiKeys.find((k) => k.id === id)?.name;
  const roleSubjectCount = (role: string) =>
    countRoleSubject({ role, members });
  const invalidatePolicies = useInvalidateByIds("listAccessPolicies");
  const deletePolicyMutation = useMutation({
    ...deleteAccessPolicyMutation(),
    onSuccess: invalidatePolicies,
  });
  const deletePolicy = useRowAction({
    item: "access policy",
    run: (policy: AccessPolicy) =>
      deletePolicyMutation.mutateAsync({ path: { id: policy.id } }),
  });
  const modal = useEditModal<AccessPolicy>();
  const navigate = useNavigate();
  const openNew = friendly
    ? () => void navigate("/access-policies/new")
    : modal.openNew;
  const [search, setSearch] = useState("");

  const subjectNames = { memberEmail, apiKeyName };
  const searchable = (policy: AccessPolicy) => {
    if (!friendly) return policy.name;
    const { who, where, as } = policyWords(policy, subjectNames);
    return [policy.name, who, where, as].join(" ");
  };
  const filtered = policies.filter((p) =>
    searchable(p).toLowerCase().includes(search.trim().toLowerCase()),
  );

  const policyActions = (p: AccessPolicy) => (
    <div
      className="flex justify-end"
      onClick={(e) => e.stopPropagation()}
      role="presentation"
    >
      <Dropdown portal placement="bottom-end">
        <Dropdown.Trigger>
          <IconButton variant="ghost" aria-label={`Actions for ${p.name}`}>
            <EllipsisVerticalIcon className="w-4 h-4" />
          </IconButton>
        </Dropdown.Trigger>

        <Dropdown.Panel className="w-40 py-1">
          <RestrictedAction permission="AccessPolicyManage">
            <Dropdown.Item
              label="Edit"
              onSelect={() => modal.openEdit(p)}
              className="gap-2.5 px-3 py-2"
            >
              <PencilSquareIcon className="w-4 h-4" />
              Edit
            </Dropdown.Item>
          </RestrictedAction>
          <RestrictedAction permission="AccessPolicyManage">
            <Dropdown.Item
              label="Delete"
              variant="danger"
              onSelect={() => deletePolicy.open(p)}
              className="gap-2.5 px-3 py-2"
            >
              <TrashIcon className="w-4 h-4" />
              Delete
            </Dropdown.Item>
          </RestrictedAction>
        </Dropdown.Panel>
      </Dropdown>
    </div>
  );

  const columns: Column<AccessPolicy>[] = [
    {
      key: "name",
      header: "Name",
      render: (p) => (
        <span className="text-sm font-medium text-text-primary">{p.name}</span>
      ),
    },
    {
      key: "action",
      header: "Action",
      render: (p) => <ActionCell policy={p} />,
    },
    {
      key: "subject",
      header: "Subject",
      render: (p) => (
        <SubjectCell
          policy={p}
          memberEmail={memberEmail}
          apiKeyName={apiKeyName}
          roleSubjectCount={roleSubjectCount}
        />
      ),
    },
    {
      key: "devices",
      header: "Devices",
      render: (p) => <DevicesCell policy={p} />,
    },
    {
      key: "logins",
      header: "Logins",
      render: (p) => <LoginsCell policy={p} />,
    },
    {
      key: "created",
      header: "Created",
      render: (p) => (
        <span className="text-xs font-mono text-text-muted whitespace-nowrap">
          {formatRelative(p.created_at)}
        </span>
      ),
    },
    {
      key: "actions",
      header: "",
      headerClassName: "w-16",
      render: policyActions,
    },
  ];

  if (!isLoading && !error && policies.length === 0) {
    return (
      <>
        <EmptyState
          accent={isNewNamespace ? "yellow" : "primary"}
          icon={
            isNewNamespace ? (
              <ExclamationTriangleIcon className="w-8 h-8" />
            ) : (
              <ShieldCheckIcon className="w-8 h-8" />
            )
          }
          overline={isNewNamespace ? "Access Blocked" : "Identity Access"}
          title={
            isNewNamespace ? "SSH is blocked for everyone" : "Access Policies"
          }
          description={
            isNewNamespace
              ? "This namespace has no policies, so every SSH login is denied. Add a policy to allow access."
              : "Decide who may reach which devices, as which login. Policies are default-deny; deny rules win over allow."
          }
          features={[
            {
              icon: <UsersIcon className="w-5 h-5" />,
              title: "Subject-based",
              description:
                "Grant access to all members, a role, or a single member.",
            },
            {
              icon: <TagIcon className="w-5 h-5" />,
              title: "Device Scoping",
              description: "Target all devices, or scope to specific tags.",
            },
            {
              icon: <CommandLineIcon className="w-5 h-5" />,
              title: "Login Control",
              description:
                "Allow any login, or restrict to an explicit list of unix logins.",
            },
          ]}
        >
          <RestrictedAction permission="AccessPolicyManage">
            <Button
              size="lg"
              onClick={openNew}
              icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
            >
              {isNewNamespace ? "Add policy" : "Add your first policy"}
            </Button>
          </RestrictedAction>
        </EmptyState>

        <AccessPolicyModal
          open={modal.isOpen}
          editPolicy={modal.target}
          onClose={modal.close}
        />
      </>
    );
  }

  return (
    <div>
      <PageHeader
        icon={<ShieldCheckIcon className="w-6 h-6" />}
        overline={sectionTitle}
        title={friendly ? "Policies" : "Access Policies"}
        description="Control who may reach which devices, as which login."
      >
        <RestrictedAction permission="AccessPolicyManage">
          <Button
            onClick={openNew}
            icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
          >
            Add Policy
          </Button>
        </RestrictedAction>
      </PageHeader>

      <SearchField
        className="mb-3"
        value={search}
        onChange={setSearch}
        placeholder={
          friendly
            ? "Search by person, tag, login or name…"
            : "Search policies by name…"
        }
        aria-label={
          friendly ? "Search access policies" : "Search access policies by name"
        }
      />

      <ApiErrorCallout error={error} />

      {friendly && filtered.length > 0 ? (
        <FriendlyPolicies
          policies={filtered}
          names={subjectNames}
          actions={(policy) => (
            <RowActions
              actions={[
                {
                  label: "Delete",
                  name: policy.name,
                  icon: <TrashIcon />,
                  permission: "AccessPolicyManage",
                  onSelect: () => deletePolicy.open(policy),
                  danger: true,
                },
              ]}
            />
          )}
        />
      ) : (
        <DataTable
          columns={columns}
          data={filtered}
          rowKey={(p) => p.id}
          isLoading={isLoading}
          loadingMessage="Loading access policies..."
          emptyMessage={
            search
              ? `No policies match "${search}"`
              : "No access policies found"
          }
          onRowClick={modal.openEdit}
          rowClassName={() => "cursor-pointer"}
        />
      )}

      <AccessPolicyModal
        open={modal.isOpen}
        editPolicy={modal.target}
        onClose={modal.close}
      />

      <ConfirmDialog
        open={!!deletePolicy.target}
        onClose={deletePolicy.close}
        onConfirm={deletePolicy.confirm}
        icon={<TrashIcon />}
        title="Delete access policy"
        description={
          <>
            <ObjectName>{deletePolicy.target?.name}</ObjectName> stops granting
            access. Anyone who reached a device only through it loses that
            access. This can't be undone.
          </>
        }
        confirmLabel="Delete policy"
        errorMessage={deletePolicy.error}
      />
    </div>
  );
}
