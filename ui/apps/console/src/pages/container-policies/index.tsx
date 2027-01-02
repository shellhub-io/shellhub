import {
  CubeIcon,
  EllipsisVerticalIcon,
  ExclamationTriangleIcon,
  LockClosedIcon,
  PencilSquareIcon,
  PlusIcon,
  TagIcon,
  TrashIcon,
  UsersIcon,
} from "@heroicons/react/24/outline";
import {
  Button,
  Dropdown,
  IconButton,
} from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  deleteContainerPolicyMutation,
  listContainerPoliciesOptions,
  type ContainerPolicy,
} from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyState from "@/components/common/EmptyState";
import ObjectName from "@/components/common/ObjectName";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useNavSectionTitle } from "@/components/layout/navSections";
import {
  DevicesChips,
  PolicyChip,
  SubjectChip,
} from "@/components/policies/PolicyChips";
import { CHIP_ICON } from "@/components/policies/policyStyles";
import { useEditModal } from "@/hooks/useEditModal";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useRowAction } from "@/hooks/useRowAction";
import ContainerPolicyModal from "./ContainerPolicyModal";
import { formatLabel } from "./labels";

function ContainersCell({ policy }: { policy: ContainerPolicy }) {
  const labels = Object.entries(policy.labels);
  if (labels.length === 0) {
    return (
      <PolicyChip icon={<CubeIcon className={CHIP_ICON} strokeWidth={2} />}>
        All containers
      </PolicyChip>
    );
  }
  return (
    <span className="inline-flex items-center gap-1.5 flex-wrap">
      {labels.map(([key, value]) => (
        <PolicyChip
          key={key}
          tone="cyan"
          mono
          title={formatLabel([key, value])}
        >
          {formatLabel([key.replace(/^com\.docker\.compose\./, ""), value])}
        </PolicyChip>
      ))}
    </span>
  );
}

function SubjectCell({ policy }: { policy: ContainerPolicy }) {
  const { type, values } = policy.subject;
  return (
    <span className="inline-flex items-center gap-1.5 flex-wrap">
      {(type === "all-members" ? [""] : values).map((value) => (
        <SubjectChip
          key={value}
          policy={{
            subject: { type, value },
            subject_matches: policy.subject_matches,
          }}
          allowsEmptyRole
        />
      ))}
    </span>
  );
}

function OperationsCell({ policy }: { policy: ContainerPolicy }) {
  return (
    <span className="inline-flex items-center gap-1.5 flex-wrap">
      {["view", ...policy.operations].map((operation) => (
        <PolicyChip key={operation} tone="primary">
          {operation}
        </PolicyChip>
      ))}
      {policy.host_access && (
        <PolicyChip
          tone="yellow"
          icon={
            <ExclamationTriangleIcon className={CHIP_ICON} strokeWidth={2} />
          }
        >
          host access
        </PolicyChip>
      )}
    </span>
  );
}

/**
 * The container policies page: who may use which containers, and what they may do with them.
 */
export default function ContainerPolicies() {
  const sectionTitle = useNavSectionTitle("/container-policies");
  const {
    data: policies,
    isLoading,
    error,
  } = useQuery(listContainerPoliciesOptions());
  const modal = useEditModal<ContainerPolicy>();
  const invalidatePolicies = useInvalidateByIds("listContainerPolicies");
  const deletePolicyMutation = useMutation({
    ...deleteContainerPolicyMutation(),
    onSuccess: invalidatePolicies,
  });
  const deletePolicy = useRowAction({
    item: "container policy",
    run: (policy: ContainerPolicy) =>
      deletePolicyMutation.mutateAsync({ path: { id: policy.id } }),
  });

  const columns: Column<ContainerPolicy>[] = [
    {
      key: "name",
      header: "Name",
      render: (p) => (
        <span className="text-sm font-medium text-text-primary">{p.name}</span>
      ),
    },
    {
      key: "subject",
      header: "Subject",
      render: (p) => <SubjectCell policy={p} />,
    },
    {
      key: "hosts",
      header: "Hosts",
      render: (p) => <DevicesChips filter={p.filter} noun="hosts" />,
    },
    {
      key: "containers",
      header: "Containers",
      render: (p) => <ContainersCell policy={p} />,
    },
    {
      key: "operations",
      header: "Operations",
      render: (p) => <OperationsCell policy={p} />,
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
              <Dropdown.Item
                label="Edit"
                onSelect={() => modal.openEdit(p)}
                className="gap-2.5 px-3 py-2"
              >
                <PencilSquareIcon className="w-4 h-4" />
                Edit
              </Dropdown.Item>
              <Dropdown.Item
                label="Delete"
                variant="danger"
                onSelect={() => deletePolicy.open(p)}
                className="gap-2.5 px-3 py-2"
              >
                <TrashIcon className="w-4 h-4" />
                Delete
              </Dropdown.Item>
            </Dropdown.Panel>
          </Dropdown>
        </div>
      ),
    },
  ];

  const editor = (
    <ContainerPolicyModal
      open={modal.isOpen}
      editPolicy={modal.target}
      onClose={modal.close}
    />
  );
  const addPolicy = (
    <RestrictedAction permission="AccessPolicyManage">
      <Button
        onClick={modal.openNew}
        icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
      >
        Add Policy
      </Button>
    </RestrictedAction>
  );

  return (
    <>
      {policies?.length === 0 ? (
        <EmptyState
          icon={<LockClosedIcon className="w-8 h-8" />}
          overline={sectionTitle ?? "Containers"}
          title="No one can use containers yet"
          description="Add a policy to say which containers someone may use."
          features={[
            {
              icon: <TagIcon className="w-5 h-5" />,
              title: "By label",
              description:
                "Pick containers by their Docker labels, such as a Compose project.",
            },
            {
              icon: <CubeIcon className="w-5 h-5" />,
              title: "By operation",
              description: "Let someone read logs without changing anything.",
            },
            {
              icon: <UsersIcon className="w-5 h-5" />,
              title: "By subject",
              description: "All members, a role, one member or an API key.",
            },
          ]}
        >
          {addPolicy}
        </EmptyState>
      ) : (
        <div>
          <PageHeader
            icon={<LockClosedIcon className="w-6 h-6" />}
            overline={sectionTitle}
            title="Access Policies"
            description="Control who may use which containers, and what they may do."
          >
            {addPolicy}
          </PageHeader>

          <ApiErrorCallout error={error} />

          <DataTable
            columns={columns}
            data={policies ?? []}
            rowKey={(p) => p.id}
            isLoading={isLoading}
            loadingMessage="Loading container policies..."
            emptyMessage="No container policies found"
            onRowClick={modal.openEdit}
            rowClassName={() => "cursor-pointer"}
          />

          <ConfirmDialog
            open={!!deletePolicy.target}
            onClose={deletePolicy.close}
            onConfirm={deletePolicy.confirm}
            icon={<TrashIcon />}
            title="Delete container policy"
            description={
              <>
                <ObjectName>{deletePolicy.target?.name}</ObjectName> stops
                applying to new connections. Connections already open keep what
                it granted until they end. This can't be undone.
              </>
            }
            confirmLabel="Delete policy"
            errorMessage={deletePolicy.error}
          />
        </div>
      )}
      {editor}
    </>
  );
}
