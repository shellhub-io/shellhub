import { useState } from "react";
import { useWatch } from "react-hook-form";
import { useHandOverSignOut } from "@/hooks/useHandOverSignOut";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { useAuthStore } from "@/stores/authStore";
import { profileManagedBy } from "@/pages/account/managedBy";
import { recoveryEmailIsSignInEmail } from "@/pages/account/recoveryEmail";
import FormModal from "@/components/common/FormModal";
import { isSdkError, lockoutMessage } from "@/api/errors";

import {
  changePasswordSchema,
  type ChangePasswordFormValues,
} from "@/pages/account/changePasswordSchema";
import { mfaCodeRefusal } from "@/pages/account/mfaCode";
import MfaCodeField from "@/pages/account/MfaCodeField";
import { FormPasswordField } from "@/components/common/fields/rhf";
import {
  CheckIcon,
  LockClosedIcon,
  ShieldCheckIcon,
} from "@heroicons/react/24/outline";
import MfaEnableModal from "@/components/mfa/MfaEnableModal";
import MfaDisableDialog from "@/components/mfa/MfaDisableDialog";
import { features, PRICING_URL } from "@/edition";
import { Button, Callout } from "@shellhub/design-system/primitives";
import SettingsSection from "@/components/settings/SettingsSection";
import SettingsField from "@/components/settings/SettingsField";
import SettingsSwitchCard from "@/components/settings/SettingsSwitchCard";

function ChangePasswordModal({
  open,
  onClose,
  mfaEnabled,
}: {
  open: boolean;
  onClose: () => void;
  mfaEnabled: boolean;
}) {
  const updatePw = useAuthStore((s) => s.updatePassword);
  const handOverSignOut = useHandOverSignOut();

  const form = useDrawerForm(open, changePasswordSchema, {
    current: "",
    newPw: "",
    confirmPw: "",
    mfaCode: "",
  });
  const { control, setError, clearErrors } = form;

  const [watchedCurrent, watchedNewPw, watchedConfirmPw, watchedMfaCode] =
    useWatch({
      control,
      name: ["current", "newPw", "confirmPw", "mfaCode"],
    });
  const allFilled =
    !!watchedCurrent &&
    !!watchedNewPw &&
    !!watchedConfirmPw &&
    (!mfaEnabled || !!watchedMfaCode.trim());

  const onValid = async (values: ChangePasswordFormValues) => {
    clearErrors("root");
    try {
      await handOverSignOut(
        () =>
          updatePw(
            values.current,
            values.newPw,
            mfaEnabled ? values.mfaCode.trim() : undefined,
          ),
        "Password changed. Sign in with your new password.",
      );
    } catch (err) {
      const mfaCodeRefused = mfaCodeRefusal(err);
      if (mfaCodeRefused) {
        setError("mfaCode", { type: "server", message: mfaCodeRefused });
        return;
      }

      const errorMessage =
        lockoutMessage(err) ??
        (isSdkError(err) && err.status === 403
          ? "Current password is incorrect."
          : "Failed to change password.");

      setError("root", { message: errorMessage });
    }
  };

  return (
    <FormModal
      size="sm"
      form={form}
      onSubmit={onValid}
      open={open}
      onClose={onClose}
      icon={<LockClosedIcon />}
      title="Change password"
      description={
        mfaEnabled
          ? "Enter your current password and an MFA code, then the one to replace it."
          : "Enter your current password, then the one to replace it."
      }
      submitLabel="Change password"
      submitDisabled={!allFilled}
      submitIcon={<CheckIcon className="w-4 h-4" strokeWidth={2} />}
    >
      <FormPasswordField
        name="current"
        control={control}
        id="change-pw-current"
        label="Current Password"
        autoComplete="current-password"
      />
      <FormPasswordField
        name="newPw"
        control={control}
        id="change-pw-new"
        label="New Password"
        autoComplete="new-password"
        hint="5-32 characters"
      />
      <FormPasswordField
        name="confirmPw"
        control={control}
        id="change-pw-confirm"
        label="Confirm New Password"
        autoComplete="new-password"
      />
      {mfaEnabled && <MfaCodeField control={control} id="change-pw-mfa-code" />}
    </FormModal>
  );
}

function mfaDescription(paid: boolean, passwordless: boolean): string {
  if (!paid) {
    return "A code from an authenticator app on every sign-in. Available on paid editions.";
  }

  return passwordless
    ? "A code from an authenticator app when ShellHub asks you to re-authenticate. Recovery codes are shown once, during setup."
    : "A code from an authenticator app on every sign-in. Recovery codes are shown once, during setup.";
}

/**
 * The security section of the account: the password and multi-factor authentication; for an
 * account an identity provider created, a note that the password is set there, with MFA kept; or
 * for a SAML user, a note that the identity provider manages both.
 */
export default function AccountSecurity() {
  const { origin, email, mfaEnabled, recoveryEmail, fetchUser } =
    useAuthStore();
  const managedBy = profileManagedBy(origin);
  const samlUser = managedBy === "saml";
  const passwordless = managedBy === "provider";
  const [pwModalOpen, setPwModalOpen] = useState(false);
  const [mfaEnableOpen, setMfaEnableOpen] = useState(false);
  const [mfaDisableOpen, setMfaDisableOpen] = useState(false);

  return (
    <>
      <SettingsSection
        title="Security"
        description="How you prove it's you when you sign in."
      >
        {samlUser ? (
          <SettingsField
            title="Managed by your identity provider"
            description="You sign in through SSO, so your password and multi-factor authentication are set with your identity provider, not in ShellHub."
          >
            <span className="px-1.5 py-0.5 text-2xs font-mono font-semibold uppercase tracking-wider rounded bg-primary/10 text-primary border border-primary/20">
              SSO
            </span>
          </SettingsField>
        ) : (
          <>
            {passwordless ? (
              <SettingsField
                title="Password"
                description="You sign in through your identity provider, so your password is set there, not in ShellHub."
              >
                <span className="px-1.5 py-0.5 text-2xs font-mono font-semibold uppercase tracking-wider rounded bg-primary/10 text-primary border border-primary/20">
                  SSO
                </span>
              </SettingsField>
            ) : (
              <SettingsField
                title="Password"
                description="The password you sign in with."
              >
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => setPwModalOpen(true)}
                >
                  Change Password
                </Button>
              </SettingsField>
            )}

            <SettingsSwitchCard
              icon={<ShieldCheckIcon />}
              title="Multi-factor authentication"
              description={mfaDescription(features().paid, passwordless)}
              control={
                !features().paid ? (
                  <Button
                    as="a"
                    size="sm"
                    variant="secondary"
                    href={PRICING_URL}
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    Upgrade
                  </Button>
                ) : mfaEnabled ? (
                  <div className="flex items-center gap-3">
                    <span className="px-1.5 py-0.5 text-2xs font-mono font-semibold uppercase tracking-wider rounded bg-accent-green/10 text-accent-green border border-accent-green/20">
                      Enabled
                    </span>
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() => setMfaDisableOpen(true)}
                    >
                      Disable
                    </Button>
                  </div>
                ) : (
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => setMfaEnableOpen(true)}
                  >
                    Enable MFA
                  </Button>
                )
              }
            >
              {mfaEnabled &&
                recoveryEmailIsSignInEmail(email, recoveryEmail) && (
                  <Callout variant="warning">
                    Your recovery email is the same as your sign-in email, so a
                    lost authenticator can only be recovered with your recovery
                    codes or by an administrator. Set a different recovery email
                    in your profile.
                  </Callout>
                )}
            </SettingsSwitchCard>
          </>
        )}
      </SettingsSection>
      <ChangePasswordModal
        open={pwModalOpen}
        mfaEnabled={mfaEnabled}
        onClose={() => setPwModalOpen(false)}
      />
      <MfaEnableModal
        open={mfaEnableOpen}
        onClose={() => setMfaEnableOpen(false)}
        onSuccess={() => {
          setMfaEnableOpen(false);
          void fetchUser();
        }}
        currentRecoveryEmail={recoveryEmail ?? null}
      />
      <MfaDisableDialog
        open={mfaDisableOpen}
        onClose={() => setMfaDisableOpen(false)}
        onSuccess={() => {
          setMfaDisableOpen(false);
          void fetchUser();
        }}
      />
    </>
  );
}
