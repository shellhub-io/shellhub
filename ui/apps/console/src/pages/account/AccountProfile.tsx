import { useState } from "react";
import { useWatch } from "react-hook-form";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { useAuthStore } from "@/stores/authStore";
import FormModal from "@/components/common/FormModal";
import { apiErrorFields, isSdkError, lockoutMessage } from "@/api/errors";
import { emailRefusalMessage } from "@/utils/emailRefusal";
import {
  changesAnAddress,
  editProfileSchema,
  needsCurrentPassword,
  type EditProfileFormValues,
  type CurrentProfileValues,
} from "@/pages/account/editProfileSchema";
import { mfaCodeRefusal } from "@/pages/account/mfaCode";
import MfaCodeField from "@/pages/account/MfaCodeField";
import {
  profileManagedBy,
  type ProfileManagedBy,
} from "@/pages/account/managedBy";
import { recoveryEmailIsSignInEmail } from "@/pages/account/recoveryEmail";

import {
  FormInputField,
  FormPasswordField,
} from "@/components/common/fields/rhf";
import {
  PencilSquareIcon,
  CheckIcon,
  UserCircleIcon,
} from "@heroicons/react/24/outline";
import { Button, Callout } from "@shellhub/design-system/primitives";
import PageLoader from "@/components/common/PageLoader";
import SettingsSection from "@/components/settings/SettingsSection";
import SettingsField from "@/components/settings/SettingsField";

const STALE_SIGN_IN =
  "Sign in again through your identity provider, then change the recovery email within ten minutes.";

/**
 * Edits the signed-in user's own name and emails. Changing either email asks for the current
 * password, and with mfaEnabled a code from the authenticator app or a recovery code. Where the
 * instance confirms a new address by mail (Cloud), the account keeps the old one until the link
 * sent to the new one is opened, and onEmailPending or onRecoveryEmailPending receives the new
 * address; on other editions the change applies at once. An account managedBy SAML edits only its
 * name; one managedBy a provider edits only its recovery email, with no password, which the server
 * takes only shortly after a sign-in.
 */
export function EditProfileModal({
  open,
  onClose,
  currentName,
  currentEmail,
  currentRecoveryEmail,
  managedBy,
  mfaEnabled = false,
  onEmailPending,
  onRecoveryEmailPending,
}: {
  open: boolean;
  onClose: () => void;
  currentName: string;
  currentEmail: string;
  currentRecoveryEmail: string;
  managedBy?: ProfileManagedBy;
  mfaEnabled?: boolean;
  onEmailPending?: (email: string) => void;
  onRecoveryEmailPending?: (email: string) => void;
}) {
  const updateProfile = useAuthStore((s) => s.updateProfile);
  const passwordless = managedBy === "provider";
  const emailManaged = managedBy !== undefined;
  const providerHint = "Managed by your identity provider.";

  const current: CurrentProfileValues = {
    name: currentName,
    email: currentEmail,
    recoveryEmail: currentRecoveryEmail,
    mfaEnabled,
    passwordless,
  };
  const schema = editProfileSchema(current);

  const form = useDrawerForm(open, schema, {
    name: currentName,
    email: currentEmail,
    recoveryEmail: currentRecoveryEmail,
    currentPassword: "",
    mfaCode: "",
  });
  const { control, trigger, setError, clearErrors, formState } = form;

  const watchedEmail = useWatch({ control, name: "email" });
  const watchedRecoveryEmail = useWatch({ control, name: "recoveryEmail" });
  const needsPassword = needsCurrentPassword(
    { email: watchedEmail, recoveryEmail: watchedRecoveryEmail },
    current,
  );

  const onValid = async (values: EditProfileFormValues) => {
    clearErrors("root");

    const dirty = formState.dirtyFields;
    const data: {
      name?: string;
      email?: string;
      recovery_email?: string;
      current_password?: string;
      mfa_code?: string;
    } = {};
    if (dirty.name) data.name = values.name.trim();
    if (dirty.email) data.email = values.email;
    if (dirty.recoveryEmail) data.recovery_email = values.recoveryEmail;
    if (changesAnAddress(values, current)) {
      if (!passwordless) data.current_password = values.currentPassword;
      if (mfaEnabled) data.mfa_code = values.mfaCode.trim();
    }

    try {
      await updateProfile(data);
      const saved = useAuthStore.getState();
      const heldEmail = heldAddress(data.email, saved.email);
      const heldRecoveryEmail = heldAddress(
        data.recovery_email,
        saved.recoveryEmail,
      );
      onClose();
      if (heldEmail) onEmailPending?.(heldEmail);
      if (heldRecoveryEmail) onRecoveryEmailPending?.(heldRecoveryEmail);
    } catch (err) {
      const lockout = lockoutMessage(err);
      if (lockout) {
        setError("currentPassword", { type: "server", message: lockout });
        return;
      }

      if (passwordless && isSdkError(err) && err.status === 403) {
        setError("root", { message: STALE_SIGN_IN });
        return;
      }

      if (isSdkError(err) && err.status === 403) {
        setError("currentPassword", {
          type: "server",
          message: "Current password is incorrect.",
        });
        return;
      }

      const mfaCodeRefused = mfaCodeRefusal(err);
      if (mfaCodeRefused) {
        setError("mfaCode", { type: "server", message: mfaCodeRefused });
        return;
      }

      const fields = apiErrorFields(err);

      const emailRefusal = emailRefusalMessage(fields.email);
      const recoveryEmailRefusal = emailRefusalMessage(fields.recovery_email);
      if (emailRefusal)
        setError("email", { type: "server", message: emailRefusal });
      if (recoveryEmailRefusal) {
        setError("recoveryEmail", {
          type: "server",
          message: recoveryEmailRefusal,
        });
      }
      if (emailRefusal || recoveryEmailRefusal) return;

      const status = isSdkError(err) ? err.status : undefined;
      const errorMessages: Record<number, string> = {
        400: "Some fields have invalid values. Review and try again.",
        409: "That email is already in use.",
      };
      const errorMessage =
        errorMessages[status ?? 0] ?? "Failed to update profile.";

      setError("root", { message: errorMessage });
    }
  };

  return (
    <FormModal
      form={form}
      onSubmit={onValid}
      open={open}
      onClose={onClose}
      icon={<UserCircleIcon />}
      title="Edit profile"
      description="Your name and the emails ShellHub signs you in with and writes to."
      submitLabel="Save"
      requireDirty
      submitIcon={<CheckIcon className="w-4 h-4" strokeWidth={2} />}
    >
      <FormInputField
        name="name"
        control={control}
        id="profile-name"
        label="Name"
        placeholder="Your name"
        disabled={passwordless}
        hint={passwordless ? providerHint : "1-64 characters"}
        maxLength={64}
        onValueChange={() => clearErrors("root")}
      />
      <FormInputField
        name="email"
        control={control}
        id="profile-email"
        label="Email"
        type="email"
        placeholder="you@example.com"
        disabled={emailManaged}
        hint={emailManaged ? providerHint : undefined}
        onValueChange={() => {
          void trigger("recoveryEmail");
          clearErrors("root");
        }}
      />
      <FormInputField
        name="recoveryEmail"
        control={control}
        id="profile-recovery-email"
        label="Recovery Email"
        type="email"
        placeholder="recovery@example.com"
        disabled={managedBy === "saml"}
        hint={
          managedBy === "saml"
            ? providerHint
            : `${currentRecoveryEmail ? "" : "Optional. "}Used for account recovery if you lose access.`
        }
        onValueChange={() => clearErrors("root")}
      />
      {needsPassword && !passwordless && (
        <FormPasswordField
          name="currentPassword"
          control={control}
          id="profile-current-password"
          label="Current Password"
          autoComplete="current-password"
          hint="Required to change an email."
          onValueChange={() => clearErrors("root")}
        />
      )}
      {needsPassword && mfaEnabled && (
        <MfaCodeField
          control={control}
          id="profile-mfa-code"
          onValueChange={() => clearErrors("root")}
        />
      )}
    </FormModal>
  );
}

function heldAddress(
  requested: string | undefined,
  saved: string | null,
): string | undefined {
  if (requested === undefined) return undefined;
  return (saved ?? "").toLowerCase() === requested.toLowerCase()
    ? undefined
    : requested;
}

/**
 * The profile section of the account: name, email and recovery email, and the modal that edits
 * them.
 */
export default function AccountProfile() {
  const { name, email, recoveryEmail, origin, mfaEnabled } = useAuthStore();
  const [editModalOpen, setEditModalOpen] = useState(false);
  const [pendingEmail, setPendingEmail] = useState("");
  const [pendingRecoveryEmail, setPendingRecoveryEmail] = useState("");

  if (!name && !email) {
    return <PageLoader label="Loading profile" padding="lg" />;
  }

  return (
    <>
      <SettingsSection
        title="Profile"
        description="How you appear in ShellHub and how it reaches you."
        action={
          <Button
            size="sm"
            variant="secondary"
            onClick={() => setEditModalOpen(true)}
            icon={<PencilSquareIcon className="w-4 h-4" />}
          >
            Edit
          </Button>
        }
      >
        <SettingsField title="Name" description="Your display name.">
          <span className="text-sm font-mono text-text-secondary">{name}</span>
        </SettingsField>

        <SettingsField
          title="Email"
          description="How you sign in and where account mail goes."
        >
          <span className="text-sm font-mono text-text-secondary">{email}</span>
          {pendingEmail && (
            <Callout variant="info" className="mt-2">
              We sent a confirmation link to {pendingEmail}. Your email changes
              once you open it.
            </Callout>
          )}
        </SettingsField>

        <SettingsField
          title="Recovery email"
          description="Where account recovery goes if you lose access."
        >
          <span className="text-sm font-mono text-text-secondary">
            {recoveryEmail || (
              <span className="text-text-muted italic font-sans">Not set</span>
            )}
          </span>
          {pendingRecoveryEmail && (
            <Callout variant="info" className="mt-2">
              We sent a confirmation link to {pendingRecoveryEmail}. Your
              recovery email changes once you open it.
            </Callout>
          )}
          {recoveryEmailIsSignInEmail(email, recoveryEmail) && (
            <Callout variant="warning" className="mt-2">
              Your recovery email is the same as your sign-in email, so it
              cannot help you recover your account. Set a different one.
            </Callout>
          )}
        </SettingsField>
      </SettingsSection>
      <EditProfileModal
        open={editModalOpen}
        onClose={() => setEditModalOpen(false)}
        currentName={name ?? ""}
        currentEmail={email ?? ""}
        currentRecoveryEmail={recoveryEmail ?? ""}
        managedBy={profileManagedBy(origin)}
        mfaEnabled={mfaEnabled}
        onEmailPending={setPendingEmail}
        onRecoveryEmailPending={setPendingRecoveryEmail}
      />
    </>
  );
}
