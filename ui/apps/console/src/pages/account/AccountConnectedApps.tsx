import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  CommandLineIcon,
  SparklesIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import { Badge, Button, Callout } from "@shellhub/design-system/primitives";
import {
  listMcpGrantsOptions,
  revokeMcpGrantMutation,
  type McpOAuthGrant,
} from "@/client";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import SettingsSection from "@/components/settings/SettingsSection";
import { clientDisplayName, isolate } from "@/utils/bidi";
import { machineKeyPrefix, machineLabel } from "@/utils/machine";
import { formatDateFull } from "@/utils/date";

/**
 * The clients the person allowed to act for them through OAuth: the command line on each machine
 * it signed in on, and the AI clients on the MCP endpoint. Each shows its name and its machine or
 * host, the namespaces it may act in, when it was allowed and last used, and a way to disconnect
 * it, which stops its tokens at once, closes the sessions it holds and, for the command line,
 * removes the machine's SSH key.
 */
export default function AccountConnectedApps() {
  const grants = useQuery(listMcpGrantsOptions());
  const { namespaces } = useNamespaces();
  const invalidate = useInvalidateByIds("listMcpGrants");
  const revoke = useMutation({
    ...revokeMcpGrantMutation(),
    onSuccess: invalidate,
  });
  const [revoking, setRevoking] = useState<McpOAuthGrant | null>(null);
  const label = (grant: McpOAuthGrant) =>
    grant.machine
      ? `${clientDisplayName(grant.client_name)} on ${machineLabel(grant.machine_name, grant.machine)}`
      : clientDisplayName(grant.client_name);
  const revokingName = revoking ? isolate(label(revoking)) : "";

  const nameOf = (tenantId: string) =>
    namespaces.find((ns) => ns.tenant_id === tenantId)?.name ?? tenantId;

  return (
    <SettingsSection
      title="Connected apps"
      description="The command line on your machines, and the AI clients you allowed to act as you over the MCP endpoint."
    >
      {grants.isError && (
        <Callout variant="error">Failed to load your connected apps.</Callout>
      )}
      {grants.data?.length === 0 && (
        <p className="text-sm text-text-muted">
          Nothing is connected. Run <code>shellhub login</code> on a machine, or
          connect an AI client that supports MCP sign-in.
        </p>
      )}
      <ul className="divide-y divide-border">
        {grants.data?.map((grant) => (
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
              aria-label={`Disconnect ${isolate(label(grant))}`}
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
          await revoke.mutateAsync({ path: { id: revoking.id } });
          setRevoking(null);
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
    </SettingsSection>
  );
}
