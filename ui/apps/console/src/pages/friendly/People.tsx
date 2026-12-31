import { PencilSquareIcon, TrashIcon } from "@heroicons/react/24/outline";
import { format } from "date-fns";
import { useId, useState, type ReactNode } from "react";
import type { MembershipInvitation, MemberView } from "@/client";
import DataTable, { type Column } from "@/components/common/DataTable";
import PageLoader from "@/components/common/PageLoader";
import RestrictedAction from "@/components/common/RestrictedAction";
import ConfirmAction from "@/components/friendly/ConfirmAction";
import RoleSummary from "@/components/friendly/RoleSummary";
import { roleWords } from "@/components/friendly/roleWords";
import RowActions from "@/components/friendly/RowActions";
import { features } from "@/edition";
import { useCopy } from "@/hooks/useCopy";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import type { useTeam } from "@/pages/team/useTeam";
import { useAuthStore } from "@/stores/authStore";
import { formatDateShort } from "@/utils/date";
import { isInvitationExpired } from "@/utils/invitations";
import ChangeRoleDialog from "./ChangeRoleDialog";
import InviteRow from "./InviteRow";
import LeaveDialog from "./LeaveDialog";
import RemoveMemberDialog from "./RemoveMemberDialog";
import ResendEmail from "./ResendEmail";

type Team = ReturnType<typeof useTeam>;

interface Person {
  key: string;
  name: string;
  email?: string;
  self: boolean;
  role: string;
  since: string;
  actions?: ReactNode;
}

function Who({ person }: { person: Person }) {
  return (
    <div className="flex items-center gap-3">
      <span
        aria-hidden="true"
        className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary/10 font-semibold text-primary"
      >
        {person.name.slice(0, 1).toUpperCase()}
      </span>
      <div className="min-w-0">
        <p className="break-words font-semibold text-text-primary">
          <bdi>{person.name}</bdi>
        </p>
        {person.email && (
          <p className="break-words text-sm text-text-muted">{person.email}</p>
        )}
      </div>
    </div>
  );
}

function You({ person, onLeave }: { person: Person; onLeave: () => void }) {
  const id = useId();
  const owns = person.role === "owner";

  return (
    <section aria-labelledby={id} className="mb-8">
      <h2 id={id} className="mb-2.5 text-lg font-semibold text-text-primary">
        You
      </h2>
      <div className="friendly-tile lg:!grid lg:grid-cols-[calc(32%+0.81rem)_minmax(0,1fr)_auto] lg:items-center lg:!gap-0 lg:!pl-3">
        <Who person={person} />
        <div className="max-lg:pl-[3.25rem]">
          <RoleSummary role={person.role} />
        </div>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-3 max-lg:pl-[3.25rem]">
          <div>
            <p className="font-medium text-text-primary">
              {owns ? "Since" : "Member since"}
            </p>
            <p className="text-sm text-text-muted">{person.since}</p>
          </div>
          {!owns && (
            <button
              type="button"
              className="friendly-button"
              data-tone="sheet"
              onClick={onLeave}
            >
              Leave
            </button>
          )}
        </div>
      </div>
    </section>
  );
}

function linkDate(iso: string): string {
  const date = new Date(iso);
  const days = Math.abs(date.getTime() - Date.now()) / 86_400_000;
  return format(date, days < 180 ? "MMM d" : "MMM d, yyyy");
}

function linkState(invite: MembershipInvitation, expired: boolean): string {
  if (!invite.expires_at) return "Link does not expire";
  const date = linkDate(invite.expires_at);
  return expired ? `Link expired on ${date}` : `Link works until ${date}`;
}

function Invites({
  team,
  unready,
  onRemove,
}: {
  team: Team;
  unready: MemberView[];
  onRemove: (member: MemberView) => void;
}) {
  const copy = useCopy();
  const isInstanceAdmin = useAuthStore((s) => s.isAdmin);
  const invitations = team.invitations.filter(
    ({ user }) => !team.members.some(({ id }) => id === user.id),
  );
  if (invitations.length + unready.length === 0) return null;

  const [expired, open] = [true, false].map((wanted) =>
    invitations.filter(
      (invite) => isInvitationExpired(invite.expires_at) === wanted,
    ),
  );

  const invitationRow = (invite: MembershipInvitation, late: boolean) => {
    const { email } = invite.user;
    return (
      <InviteRow
        key={invite.user.id}
        who={email}
        detail={`Invited as ${roleWords(invite.role).name.toLowerCase()}`}
        tag={late ? "Expired" : "Pending"}
        state={linkState(invite, late)}
        urgent={late}
      >
        {late ? (
          <RestrictedAction permission="NamespaceAddMember">
            <button
              type="button"
              className="friendly-button"
              data-tone="go"
              onClick={() => team.regenerateLink.open(invite)}
            >
              Invite again
            </button>
          </RestrictedAction>
        ) : (
          invite.invite_url && (
            <RestrictedAction permission="NamespaceAddMember">
              <button
                type="button"
                className="friendly-button"
                onClick={() => copy(invite.invite_url ?? "")}
              >
                Copy link
              </button>
            </RestrictedAction>
          )
        )}
        <RowActions
          actions={[
            {
              label: "Cancel the invitation of",
              name: email,
              icon: <TrashIcon />,
              onSelect: () => team.cancelInvitation.open(invite),
              permission: "NamespaceRemoveMember",
              danger: true,
            },
          ]}
        />
      </InviteRow>
    );
  };

  return (
    <section className="mb-8">
      <h2 className="mb-2.5 text-lg font-semibold text-text-primary">
        Invites
      </h2>
      <ul className="friendly-rows border-t border-border">
        {expired.map((invite) => invitationRow(invite, true))}
        {open.map((invite) => invitationRow(invite, false))}
        {unready.map((member) => {
          const { id = "", email = "", role = "observer" } = member;
          const name = member.name || email;
          const awaiting = member.status === "awaiting_approval";
          return (
            <InviteRow
              key={id}
              who={name}
              detail={`${member.name ? `${email}, ` : "Added "}as ${roleWords(role).name.toLowerCase()}`}
              quiet
              tag={awaiting ? "Awaiting approval" : "Unconfirmed"}
              state={
                awaiting
                  ? "An instance administrator has to approve it"
                  : "Email not confirmed yet"
              }
            >
              {awaiting
                ? isInstanceAdmin && (
                    <button
                      type="button"
                      className="friendly-button"
                      aria-label={`Approve the account of ${name}`}
                      onClick={() =>
                        team.approveMember.mutate({ path: { id } })
                      }
                    >
                      Approve
                    </button>
                  )
                : features().selfService && (
                    <ResendEmail email={email} name={name} />
                  )}
              <RowActions
                actions={[
                  {
                    label: "Remove",
                    name,
                    icon: <TrashIcon />,
                    onSelect: () => onRemove(member),
                    permission: "NamespaceRemoveMember",
                    danger: true,
                  },
                ]}
              />
            </InviteRow>
          );
        })}
      </ul>
    </section>
  );
}

/**
 * The people of a namespace: the signed-in user in a card of their own, with a way out unless
 * they own it, then those who are not in
 * yet, and then the others as a table, with who, their role and what it lets them do, and since
 * when. Among those not in yet the expired invitations come first, since they need sending again,
 * then the open ones, and then the members whose account is not confirmed or approved. An
 * invitation to someone who is a member already is left out. The owner is listed without actions.
 */
export default function People({
  tenantId,
  team,
}: {
  tenantId: string;
  team: Team;
}) {
  const isDesktop = useIsDesktop();
  const [leaving, setLeaving] = useState(false);
  const [removing, setRemoving] = useState<MemberView | null>(null);
  const [changing, setChanging] = useState<MemberView | null>(null);
  const { cancelInvitation, regenerateLink } = team;

  const isUnready = (member: MemberView) =>
    (member.status === "not-confirmed" ||
      member.status === "awaiting_approval") &&
    !team.isSelf(member) &&
    member.role !== "owner";
  const unready = team.members.filter(isUnready);
  const ready = team.members.filter((member) => !isUnready(member));

  const people = ready.map((member): Person => {
    const { id = "", email = "", role = "observer", added_at } = member;
    const name = member.name || email;
    const self = team.isSelf(member);
    return {
      key: id,
      name,
      email: member.name ? email : undefined,
      self,
      role,
      since: added_at ? formatDateShort(added_at) : "",
      actions: !self && role !== "owner" && (
        <RowActions
          actions={[
            {
              label: "Change the role of",
              name,
              icon: <PencilSquareIcon />,
              onSelect: () => setChanging(member),
              permission: "NamespaceEditMember",
            },
            {
              label: "Remove",
              name,
              icon: <TrashIcon />,
              onSelect: () => setRemoving(member),
              permission: "NamespaceRemoveMember",
              danger: true,
            },
          ]}
        />
      ),
    };
  });

  const columns: Column<Person>[] = [
    {
      key: "who",
      header: "Who",
      headerClassName: "w-[32%]",
      render: (person) => <Who person={person} />,
    },
    {
      key: "role",
      header: "Role",
      render: ({ role }) => <RoleSummary role={role} />,
    },
    {
      key: "since",
      header: "Since",
      render: ({ since }) => (
        <span className="whitespace-nowrap text-text-secondary">{since}</span>
      ),
    },
    {
      key: "actions",
      header: "",
      render: ({ actions }) => (
        <div className="friendly-actions flex items-center justify-end gap-1">
          {actions}
        </div>
      ),
    },
  ];

  if (team.isLoading) return <PageLoader label="Loading the team" />;

  const you = people.find(({ self }) => self);
  const others = people.filter(({ self }) => !self);

  return (
    <>
      {you && <You person={you} onLeave={() => setLeaving(true)} />}

      <Invites team={team} unready={unready} onRemove={setRemoving} />

      {others.length > 0 && (
        <>
          <h2 className="mb-2.5 text-lg font-semibold text-text-primary">
            Members
          </h2>
          {isDesktop ? (
            <DataTable
              label="Members"
              columns={columns}
              data={others}
              rowKey={(person) => person.key}
              rowClassName={() => "friendly-row"}
            />
          ) : (
            <ul className="friendly-rows border-t border-border">
              {others.map((person) => (
                <li key={person.key} className="px-3 py-4">
                  <div className="flex items-start gap-2">
                    <div className="min-w-0 flex-1">
                      <Who person={person} />
                    </div>
                    <div className="friendly-actions flex items-center gap-1">
                      {person.actions}
                    </div>
                  </div>
                  <div className="mt-2 pl-[3.25rem]">
                    <RoleSummary role={person.role} />
                    <p className="mt-1 text-sm text-text-muted">
                      Since {person.since}
                    </p>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </>
      )}

      {leaving && you && (
        <LeaveDialog
          tenantId={tenantId}
          userId={you.key}
          onClose={() => setLeaving(false)}
        />
      )}
      {removing && (
        <RemoveMemberDialog
          tenantId={tenantId}
          member={removing}
          onClose={() => setRemoving(null)}
        />
      )}
      {changing && (
        <ChangeRoleDialog
          tenantId={tenantId}
          member={changing}
          onClose={() => setChanging(null)}
        />
      )}
      {cancelInvitation.target && (
        <ConfirmAction
          title="Cancel this invitation?"
          label="Cancel invitation"
          tone="bad"
          action={cancelInvitation}
        >
          The link sent to {cancelInvitation.target.user.email} stops working.
        </ConfirmAction>
      )}
      {regenerateLink.target && (
        <ConfirmAction
          title="Invite again?"
          label="Invite again"
          tone="go"
          action={regenerateLink}
        >
          {regenerateLink.target.user.email} gets a new invitation, and the old
          link stops working.
        </ConfirmAction>
      )}
    </>
  );
}
