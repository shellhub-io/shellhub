import {
  ChevronDownIcon,
  FingerPrintIcon,
  GlobeAltIcon,
  PencilSquareIcon,
  PlusIcon,
  TrashIcon,
} from "@heroicons/react/24/outline";
import {
  Badge,
  Button,
  Callout,
  Dropdown,
  IconButton,
  Spinner,
} from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import {
  configureSamlAuthenticationMutation,
  deleteSsoConnectorMutation,
  getSsoConnector,
  listSsoConnectorsOptions,
  type AuthConnectorConfig,
} from "@/client";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import SettingsSection from "@/components/settings/SettingsSection";
import { adminQueryDefaults } from "@/hooks/adminQueryDefaults";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import ConnectorModal from "./ConnectorModal";
import {
  CONNECTOR_TYPES,
  connectorTypeLabel,
  type ConnectorType,
} from "./connectorSchema";
import SamlConfigModal from "./SamlConfigModal";
import type { SamlSettings } from "./samlSchema";
import { signInChangeError } from "./signInChangeError";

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
  badge,
  detail,
  actions,
}: {
  icon: ReactNode;
  name: string;
  badge?: ReactNode;
  detail: ReactNode;
  actions: ReactNode;
}) {
  return (
    <li className="flex items-center justify-between gap-3 px-5 py-4">
      <div className="flex items-center gap-3 min-w-0">
        <span className="shrink-0 text-text-muted">{icon}</span>
        <div className="min-w-0">
          <div className="flex items-center gap-2 min-w-0">
            <p className="text-sm font-medium text-text-primary truncate">
              {name}
            </p>
            {badge}
          </div>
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

function AddProviderMenu({
  offerSaml,
  onSaml,
  onConnector,
}: {
  offerSaml: boolean;
  onSaml: () => void;
  onConnector: (type: ConnectorType) => void;
}) {
  return (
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
        {CONNECTOR_TYPES.map((option) => (
          <Dropdown.Item
            key={option.value}
            label={option.label}
            onSelect={() => onConnector(option.value)}
            className="px-3 py-2"
          >
            {option.label}
          </Dropdown.Item>
        ))}
        {offerSaml && (
          <Dropdown.Item
            label="SAML"
            onSelect={onSaml}
            className="px-3 py-2 justify-between"
          >
            SAML
            <span className="text-2xs text-text-muted">Deprecated</span>
          </Dropdown.Item>
        )}
      </Dropdown.Panel>
    </Dropdown>
  );
}

const SAML_OFF = {
  enable: false,
  idp: { entity_id: "", binding: {}, certificate: "" },
  sp: {},
};

/**
 * The single sign-on section: one list of every identity provider users may sign in through, each
 * a button on the sign-in page: the providers the embedded OIDC provider brokers, whose forms show
 * the URLs to register at the provider under publicUrl, then SAML when configured. SAML is
 * deprecated and labelled so; the instance holds at most one, so the add menu offers it, last,
 * only while it is off, and removing it turns it off. Every change takes effect on the next sign-in. onSamlChanged runs
 * after SAML is configured or turned off. The API refuses a change that would leave no way to sign
 * in, and the section says so.
 */
export default function SingleSignOn({
  saml,
  publicUrl,
  onSamlChanged,
}: {
  saml: SamlSettings | undefined;
  publicUrl: string;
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
  const samlName = saml?.name ?? "";

  const [connectorModalOpen, setConnectorModalOpen] = useState(false);
  const [samlModalOpen, setSamlModalOpen] = useState(false);
  const [newType, setNewType] = useState<ConnectorType>("oidc");
  const [editing, setEditing] = useState<AuthConnectorConfig | null>(null);
  const [removing, setRemoving] = useState<Removal | null>(null);
  const [error, setError] = useState<string | null>(null);

  const removeConnector = useMutation({
    ...deleteSsoConnectorMutation(),
    onSuccess: invalidate,
  });
  const disableSaml = useMutation({
    // eslint-disable-next-line typescript/no-deprecated -- SAML stays supported for the configurations that already use it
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
      setError(signInChangeError(err, `Failed to remove ${removing.name}.`));
    }
    setRemoving(null);
  };

  return (
    <SettingsSection
      title="Single sign-on"
      description="Identity providers users sign in through, each a button on the sign-in page."
      action={
        <AddProviderMenu
          offerSaml={!samlEnabled}
          onSaml={openSaml}
          onConnector={openNew}
        />
      }
    >
      {error && <Callout variant="error">{error}</Callout>}

      <ul className="divide-y divide-border border border-border rounded-xl bg-card">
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

        {samlEnabled && (
          <ProviderRow
            icon={<FingerPrintIcon className="w-4 h-4" />}
            name={samlName}
            badge={
              <Badge shape="pill" color="yellow">
                Deprecated
              </Badge>
            }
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
              <EditRemoveActions
                name={samlName}
                onEdit={openSaml}
                onRemove={() =>
                  setRemoving({
                    name: samlName,
                    run: () => disableSaml.mutateAsync({ body: SAML_OFF }),
                  })
                }
              />
            }
          />
        )}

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
        publicUrl={publicUrl}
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
