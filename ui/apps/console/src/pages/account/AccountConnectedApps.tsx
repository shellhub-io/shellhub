import {
  CommandLineIcon,
  GlobeAltIcon,
  SparklesIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { Badge, Button, Callout } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import {
  deleteOtherUserSessionsMutation,
  deleteUserSessionMutation,
  listMcpGrantsOptions,
  listUserSessionsOptions,
  revokeMcpGrantMutation,
  type McpOAuthGrant,
  type UserSession,
} from "@/client";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import SettingsSection from "@/components/settings/SettingsSection";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { clientDisplayName, isolate } from "@/utils/bidi";
import { formatDateFull } from "@/utils/date";
import { machineKeyPrefix, machineLabel } from "@/utils/machine";

const succeeded = () => true;
const failed = () => false;

/**
 * Where the person is signed in, in three sections: the browsers signed in to this console, the
 * command line on each machine it signed in on, and the AI clients it allowed over the MCP
 * endpoint. Every entry but this browser can be signed out or disconnected from here.
 */
export default function AccountConnectedApps() {
  const grants = useQuery(listMcpGrantsOptions());
  const commandLine = grants.data?.filter(
    (grant) => grant.client_kind === "command_line",
  );
  const aiClients = grants.data?.filter(
    (grant) => grant.client_kind !== "command_line",
  );

  return (
    <div className="space-y-12">
      <BrowserSessions />
      <SettingsSection
        title="Command line"
        description="The ShellHub command line on each machine you signed in on."
      >
        {grants.isError && (
          <Callout variant="error">
            Failed to load your command line sign-ins.
          </Callout>
        )}
        <GrantList
          label="Command line"
          grants={commandLine}
          empty={
            <>
              No machine is signed in. Run <code>shellhub login</code> on a
              machine to sign it in.
            </>
          }
        />
      </SettingsSection>
      <SettingsSection
        title="AI clients"
        description="The AI clients you allowed to act as you over the MCP endpoint."
      >
        {grants.isError && (
          <Callout variant="error">Failed to load your AI clients.</Callout>
        )}
        <GrantList
          label="AI clients"
          grants={aiClients}
          empty="No AI client is connected. Connect one that supports MCP sign-in."
        />
      </SettingsSection>
    </div>
  );
}

function browserLabel(session: UserSession) {
  return `${session.browser || "Unknown browser"} on ${session.os || "an unknown system"}`;
}

function BrowserSessions() {
  const sessions = useQuery(listUserSessionsOptions());
  const invalidate = useInvalidateByIds("listUserSessions");
  const end = useMutation({
    ...deleteUserSessionMutation(),
    onSuccess: invalidate,
  });
  const endOthers = useMutation({
    ...deleteOtherUserSessionsMutation(),
    onSuccess: invalidate,
  });
  const [ending, setEnding] = useState<UserSession | null>(null);
  const [endingOthers, setEndingOthers] = useState(false);
  const endingName = ending ? isolate(browserLabel(ending)) : "";
  const listsThisBrowser =
    sessions.data?.some((session) => session.current) ?? false;
  const others = sessions.data?.filter((session) => !session.current) ?? [];

  return (
    <SettingsSection
      title="Browsers"
      description="Where you are signed in to this console. Signing out a browser ends its session at once."
      action={
        listsThisBrowser &&
        others.length > 0 && (
          <Button
            variant="secondary"
            size="sm"
            onClick={() => setEndingOthers(true)}
          >
            Sign out of all other browsers
          </Button>
        )
      }
    >
      {sessions.isError && (
        <Callout variant="error">Failed to load your browsers.</Callout>
      )}
      {sessions.data?.length === 0 && (
        <p className="text-sm text-text-muted">
          No browser to show. This browser signed in before sign-ins were listed
          here, and shows up the next time you sign in.
        </p>
      )}
      <ul aria-label="Browsers" className="divide-y divide-border">
        {sessions.data?.map((session) => (
          <li key={session.id} className="py-4 flex items-start gap-4">
            <GlobeAltIcon className="w-5 h-5 mt-0.5 shrink-0 text-text-muted" />
            <div className="min-w-0 flex-1 space-y-1">
              <p className="text-sm font-medium text-text-primary">
                <bdi>{browserLabel(session)}</bdi>
                {session.current && (
                  <Badge color="green" className="ml-2">
                    This browser
                  </Badge>
                )}
                {session.impersonated && (
                  <Badge color="yellow" className="ml-2">
                    Support session
                  </Badge>
                )}
              </p>
              <p className="text-xs text-text-secondary">{session.remote_ip}</p>
              <p className="text-xs text-text-muted">
                Signed in {formatDateFull(session.created_at)} · last seen{" "}
                {formatDateFull(session.last_seen_at)}
              </p>
            </div>
            {!session.current && (
              <Button
                variant="secondary"
                size="sm"
                onClick={() => setEnding(session)}
                aria-label={`Sign out ${isolate(browserLabel(session))}`}
              >
                Sign out
              </Button>
            )}
          </li>
        ))}
      </ul>
      <ConfirmDialog
        open={ending !== null}
        onClose={() => {
          setEnding(null);
          end.reset();
        }}
        onConfirm={async () => {
          if (!ending) return;
          const ended = await end
            .mutateAsync({ path: { id: ending.id } })
            .then(succeeded, failed);
          if (ended) setEnding(null);
        }}
        icon={<TrashIcon className="w-5 h-5" />}
        title={`Sign out ${endingName}`}
        description="Its session ends at once, and the browser has to sign in again."
        confirmLabel="Sign out"
        variant="danger"
        errorMessage={
          end.isError
            ? `Failed to sign out ${endingName || "the browser"}. Please try again.`
            : null
        }
      />
      <ConfirmDialog
        open={endingOthers}
        onClose={() => {
          setEndingOthers(false);
          endOthers.reset();
        }}
        onConfirm={async () => {
          const ended = await endOthers.mutateAsync({}).then(succeeded, failed);
          if (ended) setEndingOthers(false);
        }}
        icon={<TrashIcon className="w-5 h-5" />}
        title="Sign out of all other browsers"
        description="Every browser but this one is signed out at once and has to sign in again."
        confirmLabel="Sign out all"
        variant="danger"
        errorMessage={
          endOthers.isError
            ? "Failed to sign out the other browsers. Please try again."
            : null
        }
      />
    </SettingsSection>
  );
}

function GrantList({
  label,
  grants,
  empty,
}: {
  label: string;
  grants: McpOAuthGrant[] | undefined;
  empty: ReactNode;
}) {
  const { namespaces } = useNamespaces();
  const invalidate = useInvalidateByIds("listMcpGrants");
  const revoke = useMutation({
    ...revokeMcpGrantMutation(),
    onSuccess: invalidate,
  });
  const [revoking, setRevoking] = useState<McpOAuthGrant | null>(null);
  const grantLabel = (grant: McpOAuthGrant) =>
    grant.machine
      ? `${clientDisplayName(grant.client_name)} on ${machineLabel(grant.machine_name, grant.machine)}`
      : clientDisplayName(grant.client_name);
  const revokingName = revoking ? isolate(grantLabel(revoking)) : "";

  const nameOf = (tenantId: string) =>
    namespaces.find((ns) => ns.tenant_id === tenantId)?.name ?? tenantId;

  return (
    <>
      {grants?.length === 0 && (
        <p className="text-sm text-text-muted">{empty}</p>
      )}
      <ul aria-label={label} className="divide-y divide-border">
        {grants?.map((grant) => (
          <li key={grant.id} className="py-4 flex items-start gap-4">
            {grant.client_kind === "command_line" ? (
              <CommandLineIcon className="w-5 h-5 mt-0.5 shrink-0 text-text-muted" />
            ) : (
              <SparklesIcon className="w-5 h-5 mt-0.5 shrink-0 text-text-muted" />
            )}
            <div className="min-w-0 flex-1 space-y-1">
              <p className="text-sm font-medium text-text-primary">
                <bdi>{clientDisplayName(grant.client_name)}</bdi>{" "}
                <span className="font-normal text-text-muted">
                  <bdi>
                    {grant.machine
                      ? machineLabel(grant.machine_name, grant.machine)
                      : grant.client_host}
                  </bdi>
                </span>
                {grant.machine && grant.machine_name && (
                  <span className="ml-2 font-mono text-xs font-normal text-text-muted">
                    {machineKeyPrefix(grant.machine)}
                  </span>
                )}
                {grant.client_built_in && (
                  <Badge color="green" className="ml-2">
                    Made by ShellHub
                  </Badge>
                )}
              </p>
              <p className="text-xs text-text-secondary">
                {grant.namespaces.map(nameOf).join(", ")}
              </p>
              <p className="text-xs text-text-muted">
                Allowed {formatDateFull(grant.created_at)} · last used{" "}
                {formatDateFull(grant.last_used_at)}
              </p>
            </div>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => setRevoking(grant)}
              aria-label={`Disconnect ${isolate(grantLabel(grant))}`}
            >
              Disconnect
            </Button>
          </li>
        ))}
      </ul>
      <ConfirmDialog
        open={revoking !== null}
        onClose={() => {
          setRevoking(null);
          revoke.reset();
        }}
        onConfirm={async () => {
          if (!revoking) return;
          const revoked = await revoke
            .mutateAsync({ path: { id: revoking.id } })
            .then(succeeded, failed);
          if (revoked) setRevoking(null);
        }}
        icon={<TrashIcon className="w-5 h-5" />}
        title={`Disconnect ${revokingName}`}
        description={
          revoking?.client_kind === "command_line"
            ? "It stops working at once, and this machine's SSH key is removed from your namespaces. Run shellhub login on it to sign in again."
            : "It stops working at once, and the sessions it holds open on devices close within 30 seconds. To use it again, connect it again."
        }
        confirmLabel="Disconnect"
        variant="danger"
        errorMessage={
          revoke.isError
            ? `Failed to disconnect ${revokingName || "the client"}. Please try again.`
            : null
        }
      />
    </>
  );
}
