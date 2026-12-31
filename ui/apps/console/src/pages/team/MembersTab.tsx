import {
  PlusIcon,
  UserGroupIcon,
  TrashIcon,
  CheckIcon,
  ArrowPathIcon,
  EnvelopeIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Button, IconButton } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { lazy, Suspense, useState } from "react";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  approveUserMutation,
  cancelMembershipInvitationMutation,
  getNamespaceMembershipInvitationList,
  getNamespaceMembershipInvitationListQueryKey,
  type MembershipInvitation,
  type MemberView,
} from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import CopyButton from "@/components/common/CopyButton";
import DataTable, { type Column } from "@/components/common/DataTable";
import ObjectName from "@/components/common/ObjectName";
import RestrictedAction from "@/components/common/RestrictedAction";
import UserBadge from "@/components/common/UserBadge";
import { useHasPermission } from "@/hooks/useHasPermission";
import {
  useInvalidateByIds,
  NAMESPACE_QUERIES,
} from "@/hooks/useInvalidateQueries";
import { useGenerateInvitationLink } from "@/hooks/useInvitationRequests";
import { useNamespaceMembers } from "@/hooks/useNamespaceRequests";
import { useRowAction } from "@/hooks/useRowAction";
import { useAuthStore } from "@/stores/authStore";
import { formatDateShort } from "@/utils/date";
import {
  invitationStatusFilter,
  isInvitationExpired,
} from "@/utils/invitations";
import { RoleBadge } from "./constants";
import MemberRoleDialog from "./MemberRoleDialog";
import RemoveMemberModal from "./RemoveMemberModal";

const AddMemberModal = lazy(() => import("./AddMemberModal"));

type Row =
  | { kind: "member"; key: string; member: MemberView }
  | { kind: "invite"; key: string; invite: MembershipInvitation };

function Badge({
  tone,
  children,
}: {
  tone: "blue" | "yellow" | "green";
  children: React.ReactNode;
}) {
  const styles = {
    blue: "bg-accent-blue/10 text-accent-blue border-accent-blue/20",
    yellow: "bg-accent-yellow/10 text-accent-yellow border-accent-yellow/20",
    green: "bg-accent-green/10 text-accent-green border-accent-green/20",
  }[tone];
  return (
    <span
      className={cn(
        "inline-flex items-center px-2 py-0.5 text-2xs font-mono font-semibold rounded border",
        styles,
      )}
    >
      {children}
    </span>
  );
}

function regenerateTitle(expired: boolean, callerHoldsLink: boolean) {
  if (expired) return "Regenerate link (invalidates the current one)";
  if (callerHoldsLink)
    return "The current link is still valid; copy it instead";
  return "Only the member who sent this invitation can copy its link; to get a new link, cancel the invitation and send it again";
}

/**
 * The members tab: who is in the namespace, in what role, and the pending invitations alongside
 * them.
 */
function MembersTab({ tenantId }: { tenantId: string }) {
  const {
    members: memberViews,
    isLoading: membersLoading,
    error: membersError,
  } = useNamespaceMembers(tenantId);

  const canListInvitations = useHasPermission("NamespaceEditMember");
  const pendingInvitations = useQuery({
    ...paginatedQueryOptions(
      getNamespaceMembershipInvitationList,
      getNamespaceMembershipInvitationListQueryKey,
      {
        path: { tenant: tenantId },
        query: {
          filter: invitationStatusFilter("pending"),
          page: 1,
          per_page: 100,
        },
      },
    ),
    enabled: !!tenantId && canListInvitations,
  });
  const invitations = canListInvitations
    ? (pendingInvitations.data?.data ?? [])
    : [];
  const invitationsError = canListInvitations ? pendingInvitations.error : null;

  const invalidateMembers = useInvalidateByIds(
    ...NAMESPACE_QUERIES,
    "listNamespaceMembers",
  );
  const approveMember = useMutation({
    ...approveUserMutation(),
    onSuccess: invalidateMembers,
  });
  const invalidateInvitations = useInvalidateByIds(
    "getNamespaceMembershipInvitationList",
  );
  const cancelInvitationMutation = useMutation({
    ...cancelMembershipInvitationMutation(),
    onSuccess: invalidateInvitations,
  });
  const cancelInvitation = useRowAction({
    item: "invitation",
    verb: "cancel",
    run: (invite: MembershipInvitation) =>
      cancelInvitationMutation.mutateAsync({
        path: { tenant: tenantId, "user-id": invite.user.id },
      }),
  });
  const regenerateLinkMutation = useGenerateInvitationLink();
  const regenerateLink = useRowAction({
    item: "invitation link",
    verb: "regenerate",
    run: (invite: MembershipInvitation) =>
      regenerateLinkMutation.mutateAsync({
        path: { tenant: tenantId },
        body: { email: invite.user.email, role: invite.role },
      }),
  });

  const currentUserEmail = useAuthStore((s) => s.email);
  const isSuperAdmin = useAuthStore((s) => s.isAdmin);

  const [addOpen, setAddOpen] = useState(false);
  const [removeTarget, setRemoveTarget] = useState<MemberView | null>(null);

  const members = memberViews
    .filter((m) => !!m.id && !!m.email)
    .sort((a, b) => (a.email ?? "").localeCompare(b.email ?? ""));

  const rows: Row[] = [
    ...invitations.map((invite): Row => ({
      kind: "invite",
      key: `invite-${invite.user.id}`,
      invite,
    })),
    ...members.map((member): Row => ({
      kind: "member",
      key: `member-${member.id}`,
      member,
    })),
  ];

  const columns: Column<Row>[] = [
    {
      key: "member",
      header: "Member",
      render: (row) => {
        const isInvite = row.kind === "invite";
        const name = isInvite ? "" : (row.member.name ?? "");
        const email = isInvite
          ? row.invite.user.email
          : (row.member.email ?? "");
        const isSelf = !isInvite && row.member.email === currentUserEmail;
        return (
          <UserBadge
            name={name}
            email={email}
            trailing={
              isSelf ? (
                <span className="text-2xs text-text-muted font-mono">
                  (you)
                </span>
              ) : undefined
            }
          />
        );
      },
    },
    {
      key: "role",
      header: "Role",
      render: (row) => (
        <RoleBadge
          role={
            row.kind === "invite"
              ? row.invite.role
              : (row.member.role ?? "observer")
          }
        />
      ),
    },
    {
      key: "status",
      header: "Status",
      render: (row) => {
        if (row.kind === "invite") {
          const expired = isInvitationExpired(row.invite.expires_at);
          return (
            <div className="flex flex-col items-start gap-1">
              <Badge tone="yellow">Pending invite</Badge>
              {row.invite.expires_at && (
                <span
                  className={cn(
                    "text-2xs",
                    expired ? "text-accent-red" : "text-text-muted",
                  )}
                >
                  {expired
                    ? "expired"
                    : `expires ${formatDateShort(row.invite.expires_at)}`}
                </span>
              )}
            </div>
          );
        }
        switch (row.member.status) {
          case "awaiting_approval":
            return <Badge tone="blue">Awaiting approval</Badge>;
          case "not-confirmed":
            return <Badge tone="yellow">Pending activation</Badge>;
          default:
            return <Badge tone="green">Active</Badge>;
        }
      },
    },
    {
      key: "joined",
      header: "Added",
      render: (row) => {
        const date =
          row.kind === "invite" ? row.invite.created_at : row.member.added_at;
        return (
          <span className="text-xs text-text-secondary whitespace-nowrap">
            {date ? formatDateShort(date) : "—"}
          </span>
        );
      },
    },
    {
      key: "actions",
      header: "Actions",
      headerClassName: "text-right",
      render: (row) => {
        if (row.kind === "invite") {
          const inv = row.invite;
          const expired = isInvitationExpired(inv.expires_at);
          return (
            <div className="flex items-center justify-end gap-1">
              {inv.invite_url && (
                <RestrictedAction permission="NamespaceAddMember">
                  <CopyButton text={inv.invite_url} />
                </RestrictedAction>
              )}
              <RestrictedAction permission="NamespaceAddMember">
                <IconButton
                  variant="ghost"
                  disabled={!expired}
                  title={regenerateTitle(expired, Boolean(inv.invite_url))}
                  aria-label="Regenerate invitation link"
                  onClick={() => regenerateLink.open(inv)}
                >
                  <ArrowPathIcon className="w-4 h-4" />
                </IconButton>
              </RestrictedAction>
              <RestrictedAction permission="NamespaceRemoveMember">
                <IconButton
                  variant="danger"
                  title="Cancel invitation"
                  aria-label="Cancel invitation"
                  onClick={() => cancelInvitation.open(inv)}
                >
                  <TrashIcon className="w-4 h-4" />
                </IconButton>
              </RestrictedAction>
            </div>
          );
        }

        const m = row.member;
        if (m.email === currentUserEmail || m.role === "owner") return null;
        return (
          <div className="flex items-center justify-end gap-1">
            {m.status === "awaiting_approval" && isSuperAdmin && (
              <IconButton
                variant="primary"
                title="Approve account"
                aria-label="Approve account"
                loading={approveMember.isPending}
                onClick={() =>
                  m.id && approveMember.mutate({ path: { id: m.id } })
                }
              >
                <CheckIcon className="w-4 h-4" />
              </IconButton>
            )}
            <RestrictedAction permission="NamespaceEditMember">
              <MemberRoleDialog
                tenantId={tenantId}
                memberId={m.id ?? ""}
                email={m.email ?? ""}
                role={m.role ?? "observer"}
              />
            </RestrictedAction>
            <RestrictedAction permission="NamespaceRemoveMember">
              <IconButton
                variant="danger"
                title="Remove"
                aria-label="Remove member"
                onClick={() => setRemoveTarget(m)}
              >
                <TrashIcon className="w-4 h-4" />
              </IconButton>
            </RestrictedAction>
          </div>
        );
      },
    },
  ];

  const summary = [
    membersError
      ? null
      : `${members.length} member${members.length !== 1 ? "s" : ""}`,
    invitations.length > 0 ? `${invitations.length} pending` : null,
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="animate-fade-in">
      <div className="flex items-center justify-between mb-5">
        <p className="text-sm text-text-muted">{summary}</p>
        <RestrictedAction permission="NamespaceAddMember">
          <Button
            onClick={() => setAddOpen(true)}
            icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
          >
            Add Member
          </Button>
        </RestrictedAction>
      </div>

      <ApiErrorCallout error={membersError ?? invitationsError} />

      <DataTable
        columns={columns}
        data={rows}
        rowKey={(r) => r.key}
        isLoading={membersLoading}
        loadingMessage="Loading members..."
        rowClassName={(r) =>
          r.kind === "invite"
            ? "border-l-2 border-l-accent-yellow/40"
            : "border-l-2 border-l-transparent"
        }
        emptyState={
          membersError ? (
            <p className="text-sm text-text-muted">Members not available</p>
          ) : (
            <div className="text-center">
              <UserGroupIcon
                className="w-10 h-10 text-text-muted/30 mx-auto mb-3"
                strokeWidth={1}
              />
              <p className="text-sm text-text-muted">No members yet</p>
              <p className="text-2xs text-text-muted/60 mt-1">
                Add members to collaborate in this namespace
              </p>
            </div>
          )
        }
      />

      <Suspense fallback={null}>
        <AddMemberModal
          open={addOpen}
          onClose={() => setAddOpen(false)}
          tenantId={tenantId}
        />
      </Suspense>

      {removeTarget && (
        <RemoveMemberModal
          tenantId={tenantId}
          member={removeTarget}
          onClose={() => setRemoveTarget(null)}
        />
      )}

      <ConfirmDialog
        open={!!cancelInvitation.target}
        onClose={cancelInvitation.close}
        onConfirm={cancelInvitation.confirm}
        icon={<EnvelopeIcon />}
        title="Cancel invitation"
        description={
          <>
            The link sent to{" "}
            <ObjectName>{cancelInvitation.target?.user.email}</ObjectName> stops
            working.
          </>
        }
        confirmLabel="Cancel invitation"
        cancelLabel="Keep"
        variant="danger"
        errorMessage={cancelInvitation.error}
      />

      <ConfirmDialog
        open={!!regenerateLink.target}
        onClose={regenerateLink.close}
        onConfirm={regenerateLink.confirm}
        icon={<ArrowPathIcon />}
        title="Regenerate link"
        description={
          <>
            <ObjectName>{regenerateLink.target?.user.email}</ObjectName> gets a
            new invitation link, and the current one stops working.
          </>
        }
        confirmLabel="Regenerate link"
        variant="primary"
        errorMessage={regenerateLink.error}
      />
    </div>
  );
}

export default MembersTab;
