import { PlusIcon } from "@heroicons/react/24/outline";
import { Button, Callout, Spinner } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { paginatedQueryOptions } from "@/api/pagination";
import {
  provisioningKeyList,
  provisioningKeyListQueryKey,
  type ProvisioningKey,
} from "@/client";
import ApiErrorCallout from "@/components/common/ApiErrorCallout";
import RadioGroupField from "@/components/common/fields/RadioGroupField";
import RadioPill from "@/components/common/fields/RadioPill";
import RestrictedAction from "@/components/common/RestrictedAction";
import { useHasPermission } from "@/hooks/useHasPermission";
import { usePagedList } from "@/hooks/usePagedList";
import { useRevealProvisioningKey } from "@/hooks/useProvisioningKeyRequests";
import { methodsForNewNamespace, type Method } from "@/pages/install/methods";
import CreateProvisioningKeyModal from "@/pages/provisioning-keys/CreateProvisioningKeyModal";
import EditProvisioningKeyModal from "@/pages/provisioning-keys/EditProvisioningKeyModal";
import {
  isInstallable,
  isLegacyKey,
  isSystemKey,
  keyModeInfo,
} from "@/pages/provisioning-keys/helpers";
import ProvisioningKeysTable from "@/pages/provisioning-keys/ProvisioningKeysTable";
import RevokeProvisioningKeyDialog from "@/pages/provisioning-keys/RevokeProvisioningKeyDialog";
import { useToggleProvisioningKey } from "@/pages/provisioning-keys/useToggleProvisioningKey";
import { PER_PAGE } from "@/utils/pagination";
import InstallCommand from "./InstallCommand";

type ProvisioningKeyListParams = {
  page: number;
};

const PROVISIONING_KEY_LIST_DEFAULTS: ProvisioningKeyListParams = { page: 1 };

/**
 * Provisioning many devices unattended: the namespace's provisioning keys, all folded until one is
 * clicked, which opens its install command under its row and folds
 * again on a second click. The legacy key is listed only while it has pending devices. When
 * the key's secret cannot be loaded, or the viewer's role may not read it, the row says so instead
 * of showing a command without it; the secret is only requested for a role that may read it.
 */
export default function Fleet() {
  const {
    rows: provisioningKeys,
    totalCount,
    totalPages,
    isLoading,
    isPlaceholderData,
    error,
    pagination,
  } = usePagedList({
    prefix: "provisioningKey",
    defaults: PROVISIONING_KEY_LIST_DEFAULTS,
    query: ({ page }: ProvisioningKeyListParams) =>
      paginatedQueryOptions(provisioningKeyList, provisioningKeyListQueryKey, {
        query: {
          page,
          per_page: PER_PAGE,
          sort_by: "created_at",
          order_by: "desc",
        },
      }),
  });

  const [openName, setOpenName] = useState<string | null>(null);
  const [method, setMethod] = useState<Method>("auto");
  const [createOpen, setCreateOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<ProvisioningKey | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<ProvisioningKey | null>(
    null,
  );
  const { toggle, error: toggleError } = useToggleProvisioningKey();

  const listed = provisioningKeys.filter(
    (key) => !isLegacyKey(key) || (key.pending_devices ?? 0) > 0,
  );
  const listedCount = totalCount - (provisioningKeys.length - listed.length);
  const installable = listed.filter(isInstallable);
  const selectedKey = installable.find((k) => k.name === openName);
  const canRevealKey = useHasPermission("ProvisioningKeyReveal");
  const { key: revealedKey, error: revealError } = useRevealProvisioningKey(
    selectedKey?.name ?? null,
    canRevealKey,
  );

  const noCustomKeys =
    !provisioningKeys.some((key) => !isSystemKey(key)) && totalPages <= 1;

  return (
    <div className="space-y-6">
      <section className="space-y-3">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="text-sm font-semibold text-text-primary">
              Provisioning keys
            </h2>
            <p className="mt-0.5 text-xs text-text-muted">
              Pick the key to bake into your image. Its mode decides whether
              each device gets in.
            </p>
          </div>
          <RestrictedAction permission="ProvisioningKeyCreate">
            <Button
              size="sm"
              onClick={() => setCreateOpen(true)}
              icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
            >
              New key
            </Button>
          </RestrictedAction>
        </div>

        <ApiErrorCallout error={error} className="mb-0" />

        {isLoading ? (
          <div className="flex justify-center py-24">
            <Spinner />
          </div>
        ) : (
          <div className="animate-fade-in">
            {toggleError && (
              <p className="mb-3 text-xs text-accent-red">{toggleError}</p>
            )}
            <ProvisioningKeysTable
              data={listed}
              selectedName={selectedKey?.name}
              onSelect={(k) =>
                setOpenName(k.name === selectedKey?.name ? null : k.name)
              }
              renderInstall={(k) => (
                <div className="border-t border-primary/15 bg-primary/[0.03] px-5 py-4 space-y-4">
                  <RadioGroupField
                    label="Installation method"
                    value={method}
                    onChange={setMethod}
                    containerClassName="flex flex-wrap gap-1.5 mt-2"
                  >
                    {methodsForNewNamespace().map((m) => (
                      <RadioPill key={m.id} value={m.id} label={m.label} />
                    ))}
                  </RadioGroupField>
                  {!canRevealKey ? (
                    <Callout variant="info">
                      Your role cannot read this key, so there is no command to
                      copy. Ask an administrator for it.
                    </Callout>
                  ) : revealError ? (
                    <Callout variant="error">
                      Could not load this key, so there is no command to copy.
                      Reopen it to try again, or create a new key if it keeps
                      failing.
                    </Callout>
                  ) : (
                    <InstallCommand
                      method={method}
                      credential={{
                        name: "PROVISIONING_KEY",
                        value: revealedKey || "…",
                      }}
                      outcome={
                        <>
                          Each machine that runs this command enrolls with{" "}
                          <span className="font-medium text-text-primary">
                            {k.name}
                          </span>{" "}
                          and is {keyModeInfo(k).outcome}.
                        </>
                      }
                    />
                  )}
                </div>
              )}
              {...pagination}
              totalCount={listedCount}
              isPlaceholderData={isPlaceholderData}
              noCustomKeys={noCustomKeys}
              onCreate={() => setCreateOpen(true)}
              onEdit={setEditTarget}
              onToggleDisabled={(k) => void toggle(k)}
              onRevoke={setRevokeTarget}
            />
          </div>
        )}
      </section>

      <CreateProvisioningKeyModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onCreated={(name) => setOpenName(name)}
      />
      <EditProvisioningKeyModal
        provisioningKey={editTarget}
        onClose={() => setEditTarget(null)}
      />
      <RevokeProvisioningKeyDialog
        provisioningKey={revokeTarget}
        onRevoked={() => setRevokeTarget(null)}
      />
    </div>
  );
}
