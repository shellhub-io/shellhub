import {
  ShieldCheckIcon,
  PlusIcon,
  TagIcon,
  UsersIcon,
  CommandLineIcon,
  PencilSquareIcon,
  TrashIcon,
  EllipsisVerticalIcon,
  ExclamationTriangleIcon,
} from "@heroicons/react/24/outline";
import {
  Button,
  Dropdown,
  IconButton,
} from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { deleteAccessPolicyMutation, type AccessPolicy } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyState from "@/components/common/EmptyState";
import SearchField from "@/components/common/fields/SearchField";
import ObjectName from "@/components/common/ObjectName";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useNavSectionTitle } from "@/components/layout/navSections";
import {
  ActionChip,
  DevicesChips,
  PolicyChip,
  SubjectChip,
} from "@/components/policies/PolicyChips";
import { CHIP_ICON } from "@/components/policies/policyStyles";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useEditModal } from "@/hooks/useEditModal";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import { useRowAction } from "@/hooks/useRowAction";
import { formatRelative } from "@/utils/date";
import AccessPolicyModal from "./AccessPolicyModal";

function LoginsCell({ policy }: { policy: AccessPolicy }) {
  const isAny = policy.logins.length === 1 && policy.logins[0] === "*";
  if (isAny) {
    return (
      <PolicyChip
        icon={<CommandLineIcon className={CHIP_ICON} strokeWidth={2} />}
      >
        Any login
      </PolicyChip>
    );
  }
  return (
    <span className="inline-flex items-center gap-1.5 flex-wrap">
      {policy.logins.map((login) => (
        <PolicyChip key={login} tone="cyan" mono>
          {login}
        </PolicyChip>
      ))}
    </span>
  );
}

/**
 * The access policies page: who may reach which devices, as what. This replaces the key ACL and
 * firewall pages in new namespaces.
 */
export default function AccessPolicies() {
  const sectionTitle = useNavSectionTitle("/access-policies");
  const { policies, isLoading, error } = useAccessPolicies();
  const isNewNamespace = useNamespaceLegacy() !== true;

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
  const [search, setSearch] = useState("");

  const filtered = policies.filter((p) =>
    p.name.toLowerCase().includes(search.trim().toLowerCase()),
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
      render: (p) => <ActionChip action={p.action} />,
    },
    {
      key: "subject",
      header: "Subject",
      render: (p) => <SubjectChip policy={p} />,
    },
    {
      key: "devices",
      header: "Devices",
      render: (p) => <DevicesChips filter={p.filter} noun="devices" />,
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
      render: (p) => (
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
      ),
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
              onClick={modal.openNew}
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
        title="Access Policies"
        description="Control who may reach which devices, as which login."
      >
        <RestrictedAction permission="AccessPolicyManage">
          <Button
            onClick={modal.openNew}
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
        placeholder="Search policies by name…"
        aria-label="Search access policies by name"
      />

      <ApiErrorCallout error={error} />

      <DataTable
        columns={columns}
        data={filtered}
        rowKey={(p) => p.id}
        isLoading={isLoading}
        loadingMessage="Loading access policies..."
        emptyMessage={
          search ? `No policies match "${search}"` : "No access policies found"
        }
        onRowClick={modal.openEdit}
        rowClassName={() => "cursor-pointer"}
      />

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
