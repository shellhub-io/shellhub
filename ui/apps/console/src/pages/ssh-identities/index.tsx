import {
  FingerPrintIcon,
  PlusIcon,
  KeyIcon,
  CpuChipIcon,
  WindowIcon,
  ArrowUpTrayIcon,
  CommandLineIcon,
  ComputerDesktopIcon,
  ShieldCheckIcon,
  BoltIcon,
  PencilSquareIcon,
  TrashIcon,
  EllipsisVerticalIcon,
  NoSymbolIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import {
  Button,
  Dropdown,
  IconButton,
} from "@shellhub/design-system/primitives";
import { useState } from "react";
import { Outlet } from "react-router-dom";
import type { SshIdentity } from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import CopyButton from "@/components/common/CopyButton";
import DataTable, { type Column } from "@/components/common/DataTable";
import EmptyState from "@/components/common/EmptyState";
import ObjectName from "@/components/common/ObjectName";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import SegmentedTabs, {
  type SegmentedTab,
} from "@/components/common/SegmentedTabs";
import UserBadge from "@/components/common/UserBadge";
import IdentityRow from "@/components/friendly/IdentityRow";
import IdentityTable from "@/components/friendly/IdentityTable";
import RowActions from "@/components/friendly/RowActions";
import { useNavSectionTitle } from "@/components/layout/navSections";
import { useBrowserKeyFingerprint } from "@/hooks/useBrowserKey";
import { useEditModal } from "@/hooks/useEditModal";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import { useRowAction } from "@/hooks/useRowAction";
import {
  useDeleteSSHIdentity,
  useSSHIdentities,
} from "@/hooks/useSSHIdentityRequests";
import { useAuthStore } from "@/stores/authStore";
import { useFriendly } from "@/stores/interfaceStore";
import { formatDateFull, formatDateShort } from "@/utils/date";
import {
  shortFingerprint,
  sshIdentityEndOfLife,
  sshIdentitySource,
  type IdentityStatusTone,
} from "@/utils/sshIdentity";
import IdentityModal from "./IdentityModal";

const SOURCE_ICON = {
  manual: ArrowUpTrayIcon,
  approval: CommandLineIcon,
  browser: WindowIcon,
  cli: ComputerDesktopIcon,
};

const TIMELINE_GRID = "grid grid-cols-[6.5rem_6.5rem_6.5rem]";
const TIMELINE_LABEL =
  "text-2xs uppercase tracking-wider font-semibold text-text-muted/60";
const TIMELINE_VALUE = "text-xs text-text-muted tabular-nums whitespace-nowrap";
const EXPIRY_TONE: Record<IdentityStatusTone, string> = {
  dead: "text-accent-red",
  armed: "text-accent-yellow",
  quiet: "",
};

/**
 * The SSH identities page: the keys that may authenticate, whose they are, and how each will
 * end. Opens on the caller's own; the owner filter appears only when the server returned
 * somebody else's. The friendly interface tells each key as a sentence, broken into columns
 * where there is room for them.
 */
export default function SSHIdentities() {
  const friendly = useFriendly();
  const desktop = useIsDesktop();
  const canEdit = useHasPermission("SSHIdentityAdd");
  const sectionTitle = useNavSectionTitle("/ssh-identities");
  const userId = useAuthStore((s) => s.userId);

  const { identities, isLoading, error } = useSSHIdentities();
  const [scope, setScope] = useState<"mine" | "all">("mine");
  const browserKeyFingerprint = useBrowserKeyFingerprint();
  const isCurrentBrowser = (i: SshIdentity) =>
    i.source === "browser" && i.fingerprint === browserKeyFingerprint;
  const othersCount = identities.filter(
    (i) => i.principal_id !== userId,
  ).length;
  const shown =
    scope === "mine"
      ? identities.filter((i) => i.principal_id === userId)
      : identities;
  const scopeTabs: SegmentedTab<"mine" | "all">[] = [
    { value: "mine", label: "Mine" },
    { value: "all", label: "Everyone" },
  ];
  const revokeIdentityMutation = useDeleteSSHIdentity();
  const revokeIdentity = useRowAction({
    item: "key",
    verb: "revoke",
    run: (identity: SshIdentity) =>
      revokeIdentityMutation.mutateAsync({ path: { id: identity.id } }),
  });
  const modal = useEditModal<SshIdentity>();

  const openEdit = (identity: SshIdentity) =>
    canEdit && identity.principal_id === userId
      ? () => modal.openEdit(identity)
      : undefined;
  const revokeAction = (identity: SshIdentity) => (
    <RowActions
      actions={[
        {
          label: "Revoke",
          name: identity.name,
          icon: <TrashIcon />,
          permission:
            identity.principal_id === userId
              ? "SSHIdentityAdd"
              : "SSHIdentityManage",
          onSelect: () => revokeIdentity.open(identity),
          danger: true,
        },
      ]}
    />
  );

  const identityActions = (i: SshIdentity) => {
    const mine = i.principal_id === userId;

    return (
      <div className="flex justify-end">
        <Dropdown portal placement="bottom-end">
          <Dropdown.Trigger>
            <IconButton variant="ghost" aria-label={`Actions for ${i.name}`}>
              <EllipsisVerticalIcon className="w-4 h-4" />
            </IconButton>
          </Dropdown.Trigger>

          <Dropdown.Panel className="w-40 py-1">
            {mine && (
              <RestrictedAction permission="SSHIdentityAdd">
                <Dropdown.Item
                  label="Edit"
                  onSelect={() => modal.openEdit(i)}
                  className="gap-2.5 px-3 py-2"
                >
                  <PencilSquareIcon className="w-4 h-4" />
                  Edit
                </Dropdown.Item>
              </RestrictedAction>
            )}
            <RestrictedAction
              permission={mine ? "SSHIdentityAdd" : "SSHIdentityManage"}
            >
              <Dropdown.Item
                label="Revoke"
                variant="danger"
                onSelect={() => revokeIdentity.open(i)}
                className="gap-2.5 px-3 py-2"
              >
                <TrashIcon className="w-4 h-4" />
                Revoke
              </Dropdown.Item>
            </RestrictedAction>
          </Dropdown.Panel>
        </Dropdown>
      </div>
    );
  };

  const columns: Column<SshIdentity>[] = [
    {
      key: "name",
      header: "Name",
      render: (i) => {
        const isAutomation = i.principal_type === "api-key";
        const source = sshIdentitySource(i.source, isCurrentBrowser(i));
        const SourceIcon = SOURCE_ICON[i.source ?? "manual"] ?? KeyIcon;

        return (
          <div className="flex items-center gap-3">
            <span
              className={cn(
                "grid place-items-center w-8 h-8 rounded-lg shrink-0",
                isAutomation
                  ? "bg-accent-yellow/10 text-accent-yellow"
                  : "bg-primary/10 text-primary",
              )}
            >
              {isAutomation ? (
                <CpuChipIcon className="w-4 h-4" strokeWidth={2} />
              ) : (
                <KeyIcon className="w-4 h-4" strokeWidth={2} />
              )}
            </span>

            <div className="flex flex-col gap-0.5 min-w-0">
              <span className="text-sm font-medium text-text-primary">
                {i.name}
              </span>

              <span className="flex items-center gap-1.5 text-2xs text-text-muted">
                <span
                  // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- the image is a styled span, not a file an <img> could load
                  role="img"
                  aria-label={source.label}
                  title={source.description}
                  className={cn(
                    "shrink-0",
                    source.notable ? "text-primary" : "text-text-muted",
                  )}
                >
                  <SourceIcon className="w-3.5 h-3.5" strokeWidth={2} />
                </span>
                <code className="font-mono" title={i.fingerprint}>
                  {shortFingerprint(i.fingerprint)}
                </code>
                <CopyButton text={i.fingerprint} />
              </span>
            </div>
          </div>
        );
      },
    },
    {
      key: "user",
      header: "Principal",
      render: (i) => {
        const isAutomation = i.principal_type === "api-key";

        return (
          <UserBadge
            name={i.principal_name}
            email={isAutomation ? undefined : i.principal_email}
            secondary={isAutomation ? "API key" : undefined}
            trailing={
              !isAutomation && i.principal_id === userId ? (
                <span className="px-1.5 py-0.5 rounded text-2xs font-medium bg-primary/10 text-primary">
                  you
                </span>
              ) : undefined
            }
          />
        );
      },
    },
    {
      key: "timeline",
      header: "Timeline",
      render: (i) => {
        const end = sshIdentityEndOfLife(i);

        return (
          <dl className={TIMELINE_GRID}>
            <div className="flex flex-col gap-0.5">
              <dt className={TIMELINE_LABEL}>Added</dt>
              <dd
                className={TIMELINE_VALUE}
                title={formatDateFull(i.created_at)}
              >
                {formatDateShort(i.created_at)}
              </dd>
            </div>
            <div className="flex flex-col gap-0.5">
              <dt className={TIMELINE_LABEL}>Used</dt>
              <dd
                className={cn(TIMELINE_VALUE, !i.last_used_at && "italic")}
                title={
                  i.last_used_at ? formatDateFull(i.last_used_at) : undefined
                }
              >
                {i.last_used_at ? formatDateShort(i.last_used_at) : "never"}
              </dd>
            </div>
            <div className="flex flex-col gap-0.5">
              <dt className={TIMELINE_LABEL}>Expires</dt>
              <dd
                className={cn(
                  TIMELINE_VALUE,
                  EXPIRY_TONE[end.tone],
                  end.kind === "never" && "italic",
                )}
                title={end.title}
              >
                {end.value}
              </dd>
            </div>
          </dl>
        );
      },
    },
    {
      key: "actions",
      header: "",
      headerClassName: "w-16",
      render: identityActions,
    },
  ];

  return (
    <>
      {!isLoading && !error && identities.length === 0 ? (
        <EmptyState
          icon={<FingerPrintIcon className="w-8 h-8" />}
          overline="Identity Access"
          title={friendly ? "Identities" : "SSH Identities"}
          description="In a new namespace an SSH key is who you are. A key becomes an identity the first time you connect with it, or you can add one here ahead of time."
          features={[
            {
              icon: <BoltIcon className="w-5 h-5" />,
              title: "Approve Once",
              description:
                "Approve a key on first use; every later connection is recognized instantly.",
            },
            {
              icon: <KeyIcon className="w-5 h-5" />,
              title: "Key as Identity",
              description:
                "A stock OpenSSH client works — no wrapper, no approval on every login.",
            },
            {
              icon: <ShieldCheckIcon className="w-5 h-5" />,
              title: "Revocable",
              description:
                "Revoke a key and its next use has to be approved again.",
            },
          ]}
          footnote="Identities are scoped to this namespace."
        >
          <RestrictedAction permission="SSHIdentityAdd">
            <Button
              size="lg"
              onClick={modal.openNew}
              icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
            >
              Add a key
            </Button>
          </RestrictedAction>
        </EmptyState>
      ) : (
        <div>
          <PageHeader
            icon={<FingerPrintIcon className="w-6 h-6" />}
            overline={sectionTitle}
            title={friendly ? "Identities" : "SSH Identities"}
            description="Manage the SSH keys that are your identity in a new namespace."
          >
            <RestrictedAction permission="SSHIdentityAdd">
              <Button
                onClick={modal.openNew}
                icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
              >
                Add a key
              </Button>
            </RestrictedAction>
          </PageHeader>

          {othersCount > 0 && (
            <div className="flex items-center gap-3 mb-5 animate-fade-in">
              <SegmentedTabs
                tabs={scopeTabs}
                value={scope}
                onChange={setScope}
                label="SSH identity owner filter"
              />
            </div>
          )}

          <ApiErrorCallout error={error} />

          {friendly && shown.length > 0 ? (
            desktop ? (
              <IdentityTable
                identities={shown}
                isCurrentBrowser={isCurrentBrowser}
                onOpen={openEdit}
                actions={revokeAction}
              />
            ) : (
              <ul className="friendly-rows">
                {shown.map((identity) => (
                  <IdentityRow
                    key={identity.id}
                    identity={identity}
                    currentBrowser={isCurrentBrowser(identity)}
                    onOpen={openEdit(identity)}
                    actions={revokeAction(identity)}
                  />
                ))}
              </ul>
            )
          ) : (
            <DataTable
              columns={columns}
              data={shown}
              rowKey={(i) => i.id}
              isLoading={isLoading}
              loadingMessage="Loading SSH identities..."
              emptyMessage={
                scope === "mine"
                  ? "You have no SSH identities in this namespace"
                  : "No SSH identities in this namespace"
              }
            />
          )}

          <ConfirmDialog
            open={!!revokeIdentity.target}
            onClose={revokeIdentity.close}
            onConfirm={revokeIdentity.confirm}
            icon={<NoSymbolIcon />}
            title="Revoke key"
            description={
              <>
                <ObjectName>{revokeIdentity.target?.name}</ObjectName> is
                revoked.{" "}
                {
                  sshIdentitySource(
                    revokeIdentity.target?.source,
                    !!revokeIdentity.target &&
                      isCurrentBrowser(revokeIdentity.target),
                  ).revokeConsequence
                }
              </>
            }
            confirmLabel="Revoke key"
            errorMessage={revokeIdentity.error}
          />
        </div>
      )}
      <IdentityModal
        open={modal.isOpen}
        editIdentity={modal.target}
        onClose={modal.close}
      />
      <Outlet />
    </>
  );
}
