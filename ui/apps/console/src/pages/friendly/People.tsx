import { PencilSquareIcon, TrashIcon } from "@heroicons/react/24/outline";
import { format } from "date-fns";
import { useState, type ReactNode } from "react";
import type { MembershipInvitation, MemberView } from "@/client";
import DataTable, { type Column } from "@/components/common/DataTable";
import PageLoader from "@/components/common/PageLoader";
import RestrictedAction from "@/components/common/RestrictedAction";
import AskDialog from "@/components/friendly/AskDialog";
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
          {person.self && (
            <span className="font-normal text-text-muted"> (you)</span>
          )}
        </p>
        {person.email && (
          <p className="break-words text-sm text-text-muted">{person.email}</p>
        )}
      </div>
    </div>
  );
}

function Role({ role }: { role: string }) {
  const { name, can } = roleWords(role);
  return (
    <>
      <p className="font-medium text-text-primary">{name}</p>
      {can && <p className="text-pretty text-sm text-text-muted">{can}</p>}
    </>
  );
}

function Confirm({
  title,
  label,
  tone,
  action,
  children,
}: {
  title: string;
  label: string;
  tone: "go" | "bad";
  action: Team["cancelInvitation"];
  children: ReactNode;
}) {
  const [busy, setBusy] = useState(false);

  return (
    <AskDialog
      title={title}
      onClose={action.close}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={busy}
            onClick={action.close}
          >
            Not now
          </button>
          <button
            type="button"
            className="friendly-button"
            data-tone={tone}
            disabled={busy}
            onClick={() => {
              setBusy(true);
              void Promise.resolve(action.confirm()).finally(() =>
                setBusy(false),
              );
            }}
          >
            {label}
          </button>
        </>
      }
    >
      <p>{children}</p>
      {action.error && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {action.error}
        </p>
      )}
    </AskDialog>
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
      <ul className="friendly-rows -mx-3 border-t border-border">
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
 * The people of a namespace as a table: who, their role and what it lets them do, and since when.
 * Over it stand those who are not in yet: the expired invitations first, since they need sending
 * again, then the open ones, and then the members whose account is not confirmed or approved. An
 * invitation to someone who is a member already is left out. The owner and the signed-in user are
 * always in the table, without actions.
 */
export default function People({
  tenantId,
  team,
}: {
  tenantId: string;
  team: Team;
}) {
  const isDesktop = useIsDesktop();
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
      render: ({ role }) => <Role role={role} />,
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

  return (
    <>
      <Invites team={team} unready={unready} onRemove={setRemoving} />

      <h2 className="mb-2.5 text-lg font-semibold text-text-primary">
        Members
      </h2>
      {isDesktop ? (
        <DataTable
          label="Members"
          columns={columns}
          data={people}
          rowKey={(person) => person.key}
        />
      ) : (
        <ul className="friendly-rows border-t border-border">
          {people.map((person) => (
            <li key={person.key} className="py-4">
              <div className="flex items-start gap-2">
                <div className="min-w-0 flex-1">
                  <Who person={person} />
                </div>
                <div className="friendly-actions flex items-center gap-1">
                  {person.actions}
                </div>
              </div>
              <div className="mt-2 pl-[3.25rem]">
                <Role role={person.role} />
                <p className="mt-1 text-sm text-text-muted">
                  Since {person.since}
                </p>
              </div>
            </li>
          ))}
        </ul>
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
        <Confirm
          title="Cancel this invitation?"
          label="Cancel invitation"
          tone="bad"
          action={cancelInvitation}
        >
          The link sent to {cancelInvitation.target.user.email} stops working.
        </Confirm>
      )}
      {regenerateLink.target && (
        <Confirm
          title="Invite again?"
          label="Invite again"
          tone="go"
          action={regenerateLink}
        >
          {regenerateLink.target.user.email} gets a new invitation, and the old
          link stops working.
        </Confirm>
      )}
    </>
  );
}
