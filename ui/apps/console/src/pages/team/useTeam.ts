import { useMutation, useQuery } from "@tanstack/react-query";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  approveUserMutation,
  cancelMembershipInvitationMutation,
  getNamespaceMembershipInvitationList,
  getNamespaceMembershipInvitationListQueryKey,
  type MembershipInvitation,
  type MemberView,
} from "@/client";
import {
  useInvalidateByIds,
  NAMESPACE_QUERIES,
} from "@/hooks/useInvalidateQueries";
import { useGenerateInvitationLink } from "@/hooks/useInvitationRequests";
import { useNamespaceMembers } from "@/hooks/useNamespaceRequests";
import { useRowAction } from "@/hooks/useRowAction";
import { useAuthStore } from "@/stores/authStore";
import { invitationStatusFilter } from "@/utils/invitations";

/**
 * Who is in a namespace, by email, and the invitations nobody answered yet, at most a hundred, with
 * what can be done to each: approving an account that waits for it, and cancelling an invitation or
 * replacing its link, both as a useRowAction the caller confirms. isSelf tells the signed-in user.
 */
export function useTeam(tenantId: string) {
  const { members: memberViews, isLoading } = useNamespaceMembers(tenantId);

  const { data: pendingInvitations } = useQuery({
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
    enabled: !!tenantId,
  });
  const invitations = pendingInvitations?.data ?? [];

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

  const members = memberViews
    .filter((m) => !!m.id && !!m.email)
    .sort((a, b) => (a.email ?? "").localeCompare(b.email ?? ""));

  return {
    members,
    invitations,
    isLoading,
    approveMember,
    cancelInvitation,
    regenerateLink,
    isSelf: (member: MemberView) => member.email === currentUserEmail,
  };
}
