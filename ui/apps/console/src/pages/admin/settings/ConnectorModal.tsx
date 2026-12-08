import { useWatch } from "react-hook-form";
import { GlobeAltIcon } from "@heroicons/react/24/outline";
import {
  createSsoConnector,
  updateSsoConnector,
  type AuthConnectorConfig,
} from "@/client";
import { apiErrorFields, isSdkError } from "@/api/errors";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import FormModal from "@/components/common/FormModal";
import {
  FormCheckboxField,
  FormInputField,
  FormPasswordField,
} from "@/components/common/fields/rhf";
import CopyableURL from "./CopyableURL";
import {
  buildConnectorConfig,
  buildConnectorDefaults,
  connectorSchema,
  connectorTypeLabel,
  redirectsToProvider,
  signsOutOfProvider,
  type ConnectorFormValues,
  type ConnectorType,
} from "./connectorSchema";

interface Props {
  open: boolean;
  onClose: () => void;
  onSaved: () => void;
  existing: AuthConnectorConfig | null;
  newType: ConnectorType;
  publicUrl: string;
}

function saveErrorMessage(err: unknown): string {
  if (isSdkError(err) && err.status === 409) {
    return "A provider with this ID already exists.";
  }
  if (isSdkError(err) && err.status === 400) {
    const reason = apiErrorFields(err).config;
    return reason
      ? `The provider refused this configuration: ${reason}.`
      : "The provider refused this configuration. Check the issuer, the client and the secret, and that ShellHub can reach the provider.";
  }
  return "Failed to save the identity provider. Please try again.";
}

/**
 * Adds an identity provider of newType that the embedded OIDC provider brokers, or edits existing.
 * The type and the ID are fixed once the provider exists, since accounts are bound to identities
 * the ID names. Saving opens the provider's configuration on the server, which for OIDC reaches the issuer, so a wrong
 * one is refused here rather than on the sign-in page.
 */
export default function ConnectorModal({
  open,
  onClose,
  onSaved,
  existing,
  newType,
  publicUrl,
}: Props) {
  const form = useDrawerForm(
    open,
    connectorSchema,
    buildConnectorDefaults(existing, newType),
  );
  const { control, setError, clearErrors } = form;
  const type = useWatch({ control, name: "type" });
  const editing = existing !== null;

  const onSubmit = async (values: ConnectorFormValues) => {
    clearErrors("root");
    const body = {
      id: values.id,
      type: values.type,
      name: values.name.trim(),
      config: buildConnectorConfig(values, existing?.config ?? undefined),
    };

    try {
      if (editing) {
        await updateSsoConnector({
          path: { id: values.id },
          body,
          throwOnError: true,
        });
      } else {
        await createSsoConnector({ body, throwOnError: true });
      }
      onSaved();
      onClose();
    } catch (err) {
      setError("root", { message: saveErrorMessage(err) });
    }
  };

  return (
    <FormModal
      size="lg"
      form={form}
      onSubmit={onSubmit}
      open={open}
      onClose={onClose}
      icon={<GlobeAltIcon />}
      title={
        existing
          ? `Edit ${existing.name}`
          : `Add ${connectorTypeLabel(newType)} provider`
      }
      description="Let users sign in through a provider your organization already uses. Each one gets its own button on the sign-in page."
      submitLabel={editing ? "Save Changes" : "Add Provider"}
    >
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
        <FormInputField
          name="id"
          control={control}
          id="connector-id"
          label="ID"
          placeholder="acme"
          disabled={editing}
          hint="Names the provider in URLs. It cannot change later."
        />
        <FormInputField
          name="name"
          control={control}
          id="connector-name"
          label="Name"
          placeholder="Acme Corp"
          hint={'Shown on the button: "Continue with <name>".'}
        />
      </div>

      {type === "oidc" && (
        <FormInputField
          name="issuer"
          control={control}
          id="connector-issuer"
          label="Issuer URL"
          type="url"
          placeholder="https://idp.example.com/realms/acme"
          hint="ShellHub reads the provider's endpoints from <issuer>/.well-known/openid-configuration."
        />
      )}

      {type === "gitlab" && (
        <FormInputField
          name="baseURL"
          control={control}
          id="connector-base-url"
          label="GitLab URL"
          type="url"
          placeholder="https://gitlab.com"
          hint="Leave empty for gitlab.com."
        />
      )}

      {type === "microsoft" && (
        <FormInputField
          name="tenant"
          control={control}
          id="connector-tenant"
          label="Tenant"
          placeholder="acme.onmicrosoft.com"
          hint="Your directory's tenant ID or domain. Only its accounts sign in."
        />
      )}

      {type === "google" && (
        <FormInputField
          name="hostedDomains"
          control={control}
          id="connector-hosted-domains"
          label="Allowed domains"
          placeholder="acme.com"
          hint="Google Workspace domains whose accounts may sign in, separated by commas. Any other Google account is refused."
        />
      )}

      {type === "github" && (
        <FormInputField
          name="orgs"
          control={control}
          id="connector-orgs"
          label="Allowed organizations"
          placeholder="acme"
          hint="GitHub organizations whose members may sign in, separated by commas. Any other GitHub account is refused."
        />
      )}

      {type === "gitlab" && (
        <FormInputField
          name="groups"
          control={control}
          id="connector-groups"
          label="Allowed groups"
          placeholder="acme"
          hint="Groups whose members may sign in, separated by commas. Required on gitlab.com, where any account could sign in otherwise; ShellHub refuses one without them."
        />
      )}

      {redirectsToProvider(type) && (
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <FormInputField
            name="clientID"
            control={control}
            id="connector-client-id"
            label="Client ID"
          />
          <FormPasswordField
            name="clientSecret"
            control={control}
            id="connector-client-secret"
            label="Client secret"
          />
        </div>
      )}

      {type === "ldap" && (
        <div className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <FormInputField
              name="host"
              control={control}
              id="connector-host"
              label="Host"
              placeholder="ldap.example.com:636"
            />
            <FormInputField
              name="baseDN"
              control={control}
              id="connector-base-dn"
              label="User search base DN"
              placeholder="ou=people,dc=example,dc=com"
            />
            <FormInputField
              name="bindDN"
              control={control}
              id="connector-bind-dn"
              label="Bind DN"
              placeholder="cn=shellhub,dc=example,dc=com"
              hint="Leave empty to search anonymously."
            />
            <FormPasswordField
              name="bindPW"
              control={control}
              id="connector-bind-password"
              label="Bind password"
            />
            <FormInputField
              name="filter"
              control={control}
              id="connector-filter"
              label="User filter"
              placeholder="(objectClass=person)"
            />
            <FormInputField
              name="usernameAttr"
              control={control}
              id="connector-username-attr"
              label="Username attribute"
              hint="Matched against what the user types."
            />
            <FormInputField
              name="idAttr"
              control={control}
              id="connector-id-attr"
              label="ID attribute"
            />
            <FormInputField
              name="emailAttr"
              control={control}
              id="connector-email-attr"
              label="Email attribute"
            />
            <FormInputField
              name="nameAttr"
              control={control}
              id="connector-name-attr"
              label="Name attribute"
            />
          </div>
          <FormCheckboxField
            name="insecureNoSSL"
            control={control}
            id="connector-insecure-no-ssl"
            label="Connect without TLS"
            description="Only for a directory on a trusted network: the bind password and user passwords travel in clear."
          />
        </div>
      )}

      {redirectsToProvider(type) && (
        <div className="space-y-4">
          <CopyableURL
            id="connector-callback-url"
            title="Callback URL"
            description="Register it at the provider as the redirect URI of this client."
            urls={[`${publicUrl}/api/dex/callback`]}
          />
          {signsOutOfProvider(type) && (
            <CopyableURL
              id="connector-post-logout-uri"
              title="Post-logout redirect URIs"
              description="Register both at the provider so ShellHub can sign users out of it too: after signing out, and after switching accounts."
              urls={[
                `${publicUrl}/login?sso=signed_out`,
                `${publicUrl}/login?sso=switched`,
              ]}
            />
          )}
        </div>
      )}
    </FormModal>
  );
}
