import { KeyIcon } from "@heroicons/react/24/outline";
import { Callout, Toggle } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import {
  configureLocalAuthenticationMutation,
  getAuthenticationSettingsOptions,
} from "@/client";
import PageHeader from "@/components/common/PageHeader";
import PageLoader from "@/components/common/PageLoader";
import { adminNavSectionTitle } from "@/components/layout/adminNav";
import SettingsSwitchCard from "@/components/settings/SettingsSwitchCard";
import { adminQueryDefaults } from "@/hooks/adminQueryDefaults";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { ADMIN_AUTHENTICATION_PATH } from "@/utils/adminRoute";
import { signInChangeError } from "./signInChangeError";
import SingleSignOn from "./SingleSignOn";

/**
 * The instance authentication settings: local sign-in, then single sign-on through SAML and the
 * identity providers the embedded OIDC provider brokers. The API refuses to turn off the last
 * enabled method, and the page shows that refusal.
 */
export default function AdminAuthentication() {
  const settingsQuery = useQuery({
    ...getAuthenticationSettingsOptions(),
    ...adminQueryDefaults,
  });
  const settings = settingsQuery.data;
  const [toggleError, setToggleError] = useState<string | null>(null);

  const invalidate = useInvalidateByIds("getAuthenticationSettings", "getInfo");
  const localMutation = useMutation({
    ...configureLocalAuthenticationMutation(),
    onSuccess: invalidate,
  });

  const error =
    toggleError ??
    (settingsQuery.isError ? "Failed to load authentication settings." : null);

  const handleLocalToggle = () => {
    setToggleError(null);
    localMutation.mutate(
      { body: { enable: !settings?.local?.enabled } },
      {
        onError: (err) =>
          setToggleError(
            signInChangeError(err, "Failed to update local authentication."),
          ),
      },
    );
  };

  if (settingsQuery.isLoading) {
    return (
      <div>
        <PageHeader
          icon={<KeyIcon className="w-6 h-6" />}
          overline={adminNavSectionTitle(ADMIN_AUTHENTICATION_PATH)}
          title="Authentication"
          description="Control how users authenticate to ShellHub: local credentials and single sign-on."
        />
        <div className="mt-8">
          <PageLoader label="Loading settings..." showLabel padding="none" />
        </div>
      </div>
    );
  }

  const localEnabled = settings?.local?.enabled ?? false;

  return (
    <div>
      <PageHeader
        icon={<KeyIcon className="w-6 h-6" />}
        overline={adminNavSectionTitle(ADMIN_AUTHENTICATION_PATH)}
        title="Authentication"
        description="Control how users authenticate to ShellHub: local credentials and single sign-on."
      />

      {error && (
        <Callout variant="error" className="mb-5 max-w-2xl">
          {error}
        </Callout>
      )}

      <div className="reading-column max-w-2xl space-y-10">
        <SettingsSwitchCard
          icon={<KeyIcon />}
          title="Local authentication"
          description="Users sign in with a username and password stored in ShellHub."
          control={
            <Toggle
              enabled={localEnabled}
              disabled={localMutation.isPending}
              onChange={handleLocalToggle}
              aria-label="Toggle local authentication"
            />
          }
        />

        <SingleSignOn
          saml={settings?.saml}
          publicUrl={settings?.public_url ?? ""}
          onSamlChanged={() => {
            setToggleError(null);
            void invalidate();
          }}
        />
      </div>
    </div>
  );
}
