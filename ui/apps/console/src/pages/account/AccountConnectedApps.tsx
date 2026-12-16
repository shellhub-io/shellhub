import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { SparklesIcon, TrashIcon } from "@heroicons/react/24/outline";
import { Button, Callout } from "@shellhub/design-system/primitives";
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
import { formatDateFull } from "@/utils/date";

/**
 * The AI clients the person connected to ShellHub through the MCP endpoint's OAuth sign-in: each
 * client's name and host, the namespaces it may act in, when it was allowed and last used, and a
 * way to disconnect it, which stops its tokens at once and closes the sessions it holds.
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
  const revokingName = revoking ? isolate(clientDisplayName(revoking.client_name)) : "";

  const nameOf = (tenantId: string) =>
    namespaces.find((ns) => ns.tenant_id === tenantId)?.name ?? tenantId;

  return (
    <SettingsSection
      title="Connected apps"
      description="AI clients you allowed to act as you in ShellHub, over its MCP endpoint."
    >
      {grants.isError && (
        <Callout variant="error">Failed to load your connected apps.</Callout>
      )}
      {grants.data?.length === 0 && (
        <p className="text-sm text-text-muted">
          No AI client is connected. A client that supports MCP sign-in asks you
          to connect it the first time it reaches ShellHub.
        </p>
      )}
      <ul className="divide-y divide-border">
        {grants.data?.map((grant) => (
          <li key={grant.id} className="py-4 flex items-start gap-4">
            <SparklesIcon className="w-5 h-5 mt-0.5 shrink-0 text-text-muted" />
            <div className="min-w-0 flex-1 space-y-1">
              <p className="text-sm font-medium text-text-primary">
                <bdi>{clientDisplayName(grant.client_name)}</bdi>{" "}
                <span className="font-normal text-text-muted">
                  {grant.client_host}
                </span>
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
              aria-label={`Disconnect ${isolate(clientDisplayName(grant.client_name))}`}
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
        description="It stops working at once, and the sessions it holds open on devices close within 30 seconds. To use it again, connect it again."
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
