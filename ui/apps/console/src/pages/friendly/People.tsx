import { EnvelopeIcon, TrashIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { format } from "date-fns";
import { useState, type ReactNode } from "react";
import type { MembershipInvitation, MemberView } from "@/client";
import DataTable, { type Column } from "@/components/common/DataTable";
import PageLoader from "@/components/common/PageLoader";
import RestrictedAction from "@/components/common/RestrictedAction";
import AskDialog from "@/components/friendly/AskDialog";
import { roleWords } from "@/components/friendly/roleWords";
import RowActions from "@/components/friendly/RowActions";
import { useCopy } from "@/hooks/useCopy";
import { useIsDesktop } from "@/hooks/useIsDesktop";
import MemberRoleDialog from "@/pages/team/MemberRoleDialog";
import RemoveMemberModal from "@/pages/team/RemoveMemberModal";
import type { useTeam } from "@/pages/team/useTeam";
import { useAuthStore } from "@/stores/authStore";
import { formatDateShort } from "@/utils/date";
import { isInvitationExpired } from "@/utils/invitations";

type Team = ReturnType<typeof useTeam>;

interface Person {
  key: string;
  name: string;
  email?: string;
  self: boolean;
  role: string;
  since: string;
  note?: string;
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
        {person.note && (
          <p className="text-sm text-accent-yellow">{person.note}</p>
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

const MEMBER_NOTE: Partial<Record<string, string>> = {
  awaiting_approval: "Waiting for an administrator to approve the account",
  "not-confirmed": "Has not confirmed the email yet",
};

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
  invitations,
  onRenew,
  onCancel,
}: {
  invitations: MembershipInvitation[];
  onRenew: (invite: MembershipInvitation) => void;
  onCancel: (invite: MembershipInvitation) => void;
}) {
  const copy = useCopy();
  if (invitations.length === 0) return null;

  const [expired, open] = [true, false].map((wanted) =>
    invitations.filter(
      (invite) => isInvitationExpired(invite.expires_at) === wanted,
    ),
  );

  return (
    <section className="mb-8">
      <h2 className="mb-2.5 text-lg font-semibold text-text-primary">
        Invites
      </h2>
      <ul className="friendly-rows -mx-3 border-t border-border">
        {[...expired, ...open].map((invite) => {
          const { email } = invite.user;
          const late = expired.includes(invite);
          return (
            <li
              key={invite.user.id}
              className={cn(
                "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 px-3 py-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] sm:gap-x-0 sm:px-0 sm:py-3.5 lg:grid-cols-[32%_minmax(0,1fr)_auto]",
                late && "bg-[rgb(var(--f-sun-bg))]",
              )}
            >
              <div className="flex min-w-0 items-center gap-3 max-sm:contents sm:pl-3">
                <span
                  className={cn(
                    "flex size-10 shrink-0 items-center justify-center rounded-full max-sm:hidden",
                    late
                      ? "bg-surface text-accent-yellow"
                      : "bg-card text-text-secondary",
                  )}
                >
                  <EnvelopeIcon className="size-5" />
                </span>
                <div className="min-w-0 max-sm:contents">
                  <p className="break-words font-semibold text-text-primary">
                    {email}
                  </p>
                  <p className="text-sm text-text-secondary max-sm:order-3 max-sm:col-span-2 max-sm:mt-1">
                    Invited as {roleWords(invite.role).name.toLowerCase()}
                  </p>
                </div>
              </div>
              <div className="min-w-0 max-sm:contents sm:px-4">
                <span
                  className={cn(
                    "inline-block rounded-full px-2.5 py-0.5 text-xs font-semibold max-sm:order-2",
                    late
                      ? "bg-[rgb(var(--f-sun))] text-[rgb(var(--f-sun-ink))]"
                      : "bg-primary/10 text-primary",
                  )}
                >
                  {late ? "Expired" : "Pending"}
                </span>
                <p className="text-sm text-text-secondary max-sm:order-4 max-sm:col-span-2 sm:mt-1">
                  {linkState(invite, late)}
                </p>
              </div>
              <div className="friendly-actions flex items-center gap-1.5 max-sm:order-5 max-sm:col-span-2 max-sm:mt-3.5 sm:justify-end sm:pr-3">
                {late ? (
                  <RestrictedAction permission="NamespaceAddMember">
                    <button
                      type="button"
                      className="friendly-button"
                      data-tone="go"
                      onClick={() => onRenew(invite)}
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
                      onSelect: () => onCancel(invite),
                      permission: "NamespaceRemoveMember",
                      danger: true,
                    },
                  ]}
                />
              </div>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

/**
 * The people of a namespace as a table: who, their role and what it lets them do, and since when.
 * Over it stand the invitations nobody accepted yet, the expired ones first and marked, since those
 * need sending again. A state is told only when it is not the usual one. The owner and the signed-in
 * user have no actions.
 */
export default function People({
  tenantId,
  team,
}: {
  tenantId: string;
  team: Team;
}) {
  const isDesktop = useIsDesktop();
  const isInstanceAdmin = useAuthStore((s) => s.isAdmin);
  const [removing, setRemoving] = useState<MemberView | null>(null);
  const { approveMember, cancelInvitation, regenerateLink } = team;

  const people = team.members.map((member): Person => {
    const { id = "", email = "", role = "observer", status, added_at } = member;
    const name = member.name || email;
    const self = team.isSelf(member);
    return {
      key: id,
      name,
      email: member.name ? email : undefined,
      self,
      role,
      since: added_at ? formatDateShort(added_at) : "",
      note: MEMBER_NOTE[status ?? ""],
      actions: !self && role !== "owner" && (
        <>
          {status === "awaiting_approval" && isInstanceAdmin && (
            <button
              type="button"
              className="friendly-button"
              aria-label={`Approve the account of ${name}`}
              onClick={() => approveMember.mutate({ path: { id } })}
            >
              Approve
            </button>
          )}
          <RestrictedAction permission="NamespaceEditMember">
            <MemberRoleDialog
              tenantId={tenantId}
              memberId={id}
              email={email}
              role={role}
            />
          </RestrictedAction>
          <RowActions
            actions={[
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
        </>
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
      <Invites
        invitations={team.invitations}
        onRenew={regenerateLink.open}
        onCancel={cancelInvitation.open}
      />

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
        <RemoveMemberModal
          tenantId={tenantId}
          member={removing}
          onClose={() => setRemoving(null)}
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
