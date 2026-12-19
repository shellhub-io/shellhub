import {
  ExclamationTriangleIcon,
  CheckCircleIcon,
} from "@heroicons/react/24/outline";
import { Button, Callout } from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState, SubmitEvent, useId } from "react";
import { lockoutMessage } from "@/api/errors";
import { disableMfaMutation, requestResetMfaMutation } from "@/client";
import BaseDialog from "@/components/common/BaseDialog";
import DialogHeader from "@/components/common/DialogHeader";
import OtpCells from "@/components/mfa/OtpCells";
import { useHandOverSignOut } from "@/hooks/useHandOverSignOut";
import { useOtpInput } from "@/hooks/useOtpInput";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { profileManagedBy } from "@/pages/account/managedBy";
import {
  mfaResetCodesRejectedMessage,
  mfaResetRequestError,
} from "@/stores/authErrors";
import { useAuthStore } from "@/stores/authStore";

interface MfaDisableDialogProps {
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

type Mode = "totp" | "recovery" | "email-reset";

/**
 * Turns MFA off, after re-authenticating. It lowers the account's protection, so it asks for a
 * current factor rather than accepting the existing session as proof. The emailed-code path
 * leaves for the sign-in page instead of calling onSuccess and onClose.
 */
export default function MfaDisableDialog({
  open,
  onClose,
  onSuccess,
}: MfaDisableDialogProps) {
  const [mode, setMode] = useState<Mode>("totp");
  const dialogTitleId = useId();
  const dialogDescriptionId = useId();
  const otp = useOtpInput(6);
  const [recoveryCode, setRecoveryCode] = useState("");
  const [error, setError] = useState("");
  const [emailRequested, setEmailRequested] = useState(false);
  const requestReset = useMutation(requestResetMfaMutation());
  const requestingEmail = requestReset.isPending;
  const disable = useMutation(disableMfaMutation());
  const otpMainEmail = useOtpInput(5, true);
  const otpRecoveryEmail = useOtpInput(5, true);
  const { user, username } = useAuthStore();
  const passwordless =
    useAuthStore((s) => profileManagedBy(s.origin)) === "provider";
  const handOverSignOut = useHandOverSignOut();

  useResetOnOpen(open, () => {
    setMode(emailRequested ? "email-reset" : "totp");
    otp.reset();
    setRecoveryCode("");
    setError("");
  });

  const switchMode = (next: Mode) => {
    setError("");
    setMode(next);
  };

  const handleRequestEmailReset = async (): Promise<void> => {
    const identifier = user || username;
    if (!identifier) {
      setError("Unable to identify user. Please try again.");
      return;
    }

    setError("");
    try {
      await requestReset.mutateAsync({ body: { identifier } });
      setEmailRequested(true);
    } catch (err) {
      setError(mfaResetRequestError(err));
    }
  };

  const handleSubmit = async (e: SubmitEvent) => {
    e.preventDefault();
    setError("");

    try {
      if (mode === "totp") {
        if (!otp.isComplete) return;
        await disable.mutateAsync({ body: { code: otp.getValue() } });
      } else if (mode === "recovery") {
        if (!recoveryCode.trim()) return;
        await disable.mutateAsync({ body: { recovery_code: recoveryCode } });
      } else if (mode === "email-reset") {
        if (!otpMainEmail.isComplete || !otpRecoveryEmail.isComplete) return;
        await handOverSignOut(
          () =>
            disable.mutateAsync({
              body: {
                main_email_code: otpMainEmail.getValue(),
                recovery_email_code: otpRecoveryEmail.getValue(),
              },
            }),
          "MFA disabled. Sign in again.",
        );
        return;
      }

      setEmailRequested(false);
      otpMainEmail.reset();
      otpRecoveryEmail.reset();
      onSuccess();
      onClose();
    } catch (err) {
      const refusal =
        mode === "recovery"
          ? "Invalid recovery code"
          : mode === "email-reset"
            ? mfaResetCodesRejectedMessage
            : "Invalid verification code";
      setError(lockoutMessage(err) ?? refusal);

      if (mode === "totp") {
        otp.reset();
      } else if (mode === "email-reset") {
        otpMainEmail.reset();
        otpRecoveryEmail.reset();
      }
    }
  };

  const isComplete =
    mode === "totp"
      ? otp.isComplete
      : mode === "recovery"
        ? recoveryCode.trim() !== ""
        : otpMainEmail.isComplete && otpRecoveryEmail.isComplete;

  return (
    <BaseDialog
      open={open}
      onClose={onClose}
      size="sm"
      aria-labelledby={dialogTitleId}
      aria-describedby={dialogDescriptionId}
    >
      <DialogHeader
        icon={<ExclamationTriangleIcon />}
        iconColor="red"
        title="Disable MFA"
        description={
          passwordless
            ? "ShellHub will have no code to confirm it is you when it asks you to re-authenticate, such as to approve an SSH connection, until you turn MFA on again."
            : "Your account goes back to signing in with a password alone."
        }
        titleId={dialogTitleId}
        descriptionId={dialogDescriptionId}
        onClose={onClose}
      />
      <div className="px-6 pb-6">
        <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
          {error && <Callout variant="error">{error}</Callout>}

          {mode === "totp" ? (
            <>
              <OtpCells
                otp={otp}
                label="Verification Code"
                centered
                variant="danger"
                numeric
              />

              <div className="text-center">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => switchMode("recovery")}
                >
                  Use recovery code instead
                </Button>
              </div>
            </>
          ) : mode === "recovery" ? (
            <>
              <div>
                <label
                  htmlFor="disable-mfa-recovery-code"
                  className="block text-2xs font-mono font-semibold uppercase tracking-label text-text-muted mb-2"
                >
                  Recovery Code
                </label>
                <input
                  id="disable-mfa-recovery-code"
                  type="text"
                  value={recoveryCode}
                  onChange={(e) => setRecoveryCode(e.target.value)}
                  className="w-full px-4 py-2.5 bg-background border border-border rounded-lg text-sm text-text-primary font-mono placeholder:text-text-secondary focus:outline-none focus:border-accent-red/50 focus:ring-1 focus:ring-accent-red/20 transition-all"
                  placeholder="Enter recovery code"
                />
              </div>

              <div className="text-center space-y-2">
                <Button
                  variant="ghost"
                  size="sm"
                  fullWidth
                  onClick={() => switchMode("totp")}
                >
                  ← Use authenticator code
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  fullWidth
                  onClick={() => switchMode("email-reset")}
                >
                  Lost recovery codes? Request email reset
                </Button>
              </div>
            </>
          ) : (
            <>
              {!emailRequested ? (
                <div className="space-y-4">
                  <div className="p-4 bg-primary/5 border border-primary/20 rounded-lg">
                    <p className="text-xs text-text-muted text-center">
                      Verification codes will be sent to both email addresses
                      registered for your account.
                    </p>
                  </div>

                  <Button
                    fullWidth
                    loading={requestingEmail}
                    onClick={() => void handleRequestEmailReset()}
                  >
                    Send Verification Codes
                  </Button>

                  <div className="text-center">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => switchMode("recovery")}
                    >
                      ← Use recovery code
                    </Button>
                  </div>
                </div>
              ) : (
                <div className="space-y-4">
                  <div className="flex items-center gap-2 justify-center">
                    <CheckCircleIcon
                      className="w-5 h-5 text-accent-green"
                      strokeWidth={2}
                    />
                    <p className="text-xs font-semibold text-text-primary">
                      Emails Sent!
                    </p>
                  </div>

                  <OtpCells
                    otp={otpMainEmail}
                    label="Main Email Code"
                    centered
                    variant="danger"
                  />

                  <OtpCells
                    otp={otpRecoveryEmail}
                    label="Recovery Email Code"
                    centered
                    variant="danger"
                  />

                  <div className="text-center space-y-2">
                    <Button
                      variant="ghost"
                      size="sm"
                      fullWidth
                      onClick={() => switchMode("totp")}
                    >
                      ← Use authenticator code
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      fullWidth
                      onClick={() => void handleRequestEmailReset()}
                      loading={requestingEmail}
                    >
                      Resend codes
                    </Button>
                  </div>
                </div>
              )}
            </>
          )}

          {(mode !== "email-reset" || emailRequested) && (
            <div className="flex justify-end gap-2 pt-2">
              <Button variant="secondary" onClick={onClose}>
                Cancel
              </Button>
              <Button
                type="submit"
                variant="destructive"
                disabled={!isComplete}
                loading={disable.isPending}
              >
                Disable MFA
              </Button>
            </div>
          )}
        </form>
      </div>
    </BaseDialog>
  );
}
