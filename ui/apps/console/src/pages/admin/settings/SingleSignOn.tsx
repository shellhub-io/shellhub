import { useState, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import {
  ChevronDownIcon,
  FingerPrintIcon,
  GlobeAltIcon,
  PencilSquareIcon,
  PlusIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import {
  Button,
  Callout,
  Dropdown,
  IconButton,
  Spinner,
} from "@shellhub/design-system/primitives";
import {
  configureSamlAuthenticationMutation,
  deleteSsoConnectorMutation,
  getSsoConnector,
  listSsoConnectorsOptions,
} from "@/client";
import { isSdkError } from "@/api/errors";
import { adminQueryDefaults } from "@/hooks/adminQueryDefaults";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import SettingsSection from "@/components/settings/SettingsSection";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import ConnectorModal from "./ConnectorModal";
import SamlConfigModal from "./SamlConfigModal";
import type { SamlSettings } from "./samlSchema";
import {
  CONNECTOR_TYPES,
  connectorTypeLabel,
  type ConnectorType,
  type StoredConnector,
} from "./connectorSchema";

function hostOf(entityId: string): string {
  try {
    return new URL(entityId).host || entityId;
  } catch {
    return entityId;
  }
}

interface Removal {
  name: string;
  run: () => Promise<unknown>;
}

function ProviderRow({
  icon,
  name,
  detail,
  actions,
}: {
  icon: ReactNode;
  name: string;
  detail: ReactNode;
  actions: ReactNode;
}) {
  return (
    <li className="flex items-center justify-between gap-3 px-5 py-4">
      <div className="flex items-center gap-3 min-w-0">
        <span className="shrink-0 text-text-muted">{icon}</span>
        <div className="min-w-0">
          <p className="text-sm font-medium text-text-primary truncate">
            {name}
          </p>
          <p className="text-xs text-text-muted truncate">{detail}</p>
        </div>
      </div>
      <div className="flex items-center gap-1 shrink-0">{actions}</div>
    </li>
  );
}

function EditRemoveActions({
  name,
  onEdit,
  onRemove,
}: {
  name: string;
  onEdit: () => void;
  onRemove: () => void;
}) {
  return (
    <>
      <IconButton aria-label={`Edit ${name}`} onClick={onEdit}>
        <PencilSquareIcon className="w-4 h-4" />
      </IconButton>
      <IconButton aria-label={`Remove ${name}`} onClick={onRemove}>
        <TrashIcon className="w-4 h-4" />
      </IconButton>
    </>
  );
}

/**
 * The single sign-on section: one list of every identity provider users may sign in through, each
 * a button on the sign-in page. SAML, when configured, comes first: the instance holds at most one,
 * so the add menu offers it only while it is off, and removing it turns it off. The rest are the
 * providers the embedded OIDC provider brokers. Every change takes effect on the next sign-in.
 * onSamlChanged runs after SAML is configured or turned off. The API refuses to turn off the last
 * enabled method, and the section says so.
 */
export default function SingleSignOn({
  saml,
  onSamlChanged,
}: {
  saml: SamlSettings | undefined;
  onSamlChanged: () => void;
}) {
  const connectorsQuery = useQuery({
    ...listSsoConnectorsOptions(),
    ...adminQueryDefaults,
  });
  const connectors = connectorsQuery.data ?? [];
  const invalidate = useInvalidateByIds(
    "listSsoConnectors",
    "listAuthConnectors",
  );
  const samlEnabled = saml?.enabled ?? false;
  const samlName = saml?.name || "SAML";

  const [connectorModalOpen, setConnectorModalOpen] = useState(false);
  const [samlModalOpen, setSamlModalOpen] = useState(false);
  const [newType, setNewType] = useState<ConnectorType>("oidc");
  const [editing, setEditing] = useState<StoredConnector | null>(null);
  const [removing, setRemoving] = useState<Removal | null>(null);
  const [error, setError] = useState<string | null>(null);

  const removeConnector = useMutation({
    ...deleteSsoConnectorMutation(),
    onSuccess: invalidate,
  });
  const disableSaml = useMutation({
    ...configureSamlAuthenticationMutation(),
    onSuccess: onSamlChanged,
  });

  const openNew = (type: ConnectorType) => {
    setError(null);
    setEditing(null);
    setNewType(type);
    setConnectorModalOpen(true);
  };

  const openSaml = () => {
    setError(null);
    setSamlModalOpen(true);
  };

  const openEdit = (id: string) => {
    setError(null);
    getSsoConnector({ path: { id }, throwOnError: true })
      .then(({ data }) => {
        setEditing(data);
        setConnectorModalOpen(true);
      })
      .catch(() => setError("Failed to load the identity provider."));
  };

  const confirmRemove = async () => {
    if (!removing) return;
    try {
      await removing.run();
    } catch (err) {
      setError(
        isSdkError(err) && err.status === 400
          ? "You cannot disable all authentication methods."
          : `Failed to remove ${removing.name}.`,
      );
    }
    setRemoving(null);
  };

  return (
    <SettingsSection
      title="Single sign-on"
      description="Identity providers users sign in through, each a button on the sign-in page."
      action={
        <Dropdown placement="bottom-end">
          <Dropdown.Trigger>
            <Button
              size="sm"
              icon={<PlusIcon className="w-3.5 h-3.5" strokeWidth={2} />}
            >
              Add provider
              <ChevronDownIcon className="w-3.5 h-3.5" strokeWidth={2} />
            </Button>
          </Dropdown.Trigger>
          <Dropdown.Panel className="w-48 py-1">
            {!samlEnabled && (
              <Dropdown.Item
                label="SAML"
                onSelect={openSaml}
                className="px-3 py-2"
              >
                SAML
              </Dropdown.Item>
            )}
            {CONNECTOR_TYPES.map((option) => (
              <Dropdown.Item
                key={option.value}
                label={option.label}
                onSelect={() => openNew(option.value)}
                className="px-3 py-2"
              >
                {option.label}
              </Dropdown.Item>
            ))}
          </Dropdown.Panel>
        </Dropdown>
      }
    >
      {error && <Callout variant="error">{error}</Callout>}

      <ul className="divide-y divide-border border border-border rounded-xl bg-card">
        {samlEnabled && (
          <ProviderRow
            icon={<FingerPrintIcon className="w-4 h-4" />}
            name={samlName}
            detail={
              <>
                SAML
                {saml?.idp?.entity_id && (
                  <>
                    <span aria-hidden="true"> · </span>
                    <code className="font-mono">
                      {hostOf(saml.idp.entity_id)}
                    </code>
                  </>
                )}
              </>
            }
            actions={
              <>
                <EditRemoveActions
                  name={samlName}
                  onEdit={openSaml}
                  onRemove={() =>
                    setRemoving({
                      name: samlName,
                      run: () =>
                        disableSaml.mutateAsync({
                          body: {
                            enable: false,
                            idp: {
                              entity_id: "",
                              binding: {},
                              certificate: "",
                            },
                            sp: {},
                          },
                        }),
                    })
                  }
                />
              </>
            }
          />
        )}

        {connectorsQuery.isLoading && (
          <li className="flex items-center gap-2 px-5 py-4 text-sm text-text-muted">
            <Spinner size="sm" tone="subtle" />
            Loading providers...
          </li>
        )}

        {connectorsQuery.isError && (
          <li className="px-5 py-4">
            <Callout variant="error">
              Failed to load identity providers.
            </Callout>
          </li>
        )}

        {connectors.map((connector) => (
          <ProviderRow
            key={connector.id}
            icon={<GlobeAltIcon className="w-4 h-4" />}
            name={connector.name}
            detail={
              <>
                {connectorTypeLabel(connector.type)}
                <span aria-hidden="true"> · </span>
                <code className="font-mono">{connector.id}</code>
              </>
            }
            actions={
              <EditRemoveActions
                name={connector.name}
                onEdit={() => openEdit(connector.id)}
                onRemove={() =>
                  setRemoving({
                    name: connector.name,
                    run: () =>
                      removeConnector.mutateAsync({
                        path: { id: connector.id },
                      }),
                  })
                }
              />
            }
          />
        ))}

        {!samlEnabled &&
          connectorsQuery.isSuccess &&
          connectors.length === 0 && (
            <li className="px-5 py-4 text-sm text-text-muted">
              No identity providers configured.
            </li>
          )}
      </ul>

      <ConnectorModal
        open={connectorModalOpen}
        onClose={() => setConnectorModalOpen(false)}
        onSaved={() => void invalidate()}
        existing={editing}
        newType={newType}
      />

      <SamlConfigModal
        open={samlModalOpen}
        onClose={() => setSamlModalOpen(false)}
        onSaved={onSamlChanged}
        existingConfig={saml}
      />

      <ConfirmDialog
        open={removing !== null}
        onClose={() => setRemoving(null)}
        onConfirm={confirmRemove}
        icon={<TrashIcon />}
        title={`Remove ${removing?.name ?? "this provider"}?`}
        description="Its button leaves the sign-in page. Accounts that signed in through it keep their data, but can no longer sign in through it."
        confirmLabel="Remove"
      />
    </SettingsSection>
  );
}
