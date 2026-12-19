import { zodResolver } from "@hookform/resolvers/zod";
import { Button, Callout } from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState, SubmitEvent, useEffect } from "react";
import { useForm } from "react-hook-form";
import { useLocation, useNavigate } from "react-router-dom";
import { recoveryDisableMfa } from "@/client";
import AuthActions from "@/components/auth/AuthActions";
import { FormInputField } from "@/components/common/fields/rhf";
import ScreenIntro from "@/components/layout/ScreenIntro";
import MfaRecoveryTimeoutModal from "@/components/mfa/MfaRecoveryTimeoutModal";
import { recoveryCodeErrorMessage } from "@/stores/authErrors";
import { useAuthStore } from "@/stores/authStore";
import { resolvePostLoginRedirect } from "@/utils/navigation";
import { mfaRecoverSchema, type MfaRecoverFormValues } from "./setup/schemas";

/**
 * Finishing a password sign-in with a recovery code in place of the authenticator's code. Each
 * code works once, which the page says, because using one silently reduces what is left.
 */
export default function MfaRecover() {
  const {
    recoverWithCode,
    mfaRecoveryExpiry,
    updateMfaStatus,
    user,
    mfaToken,
    token,
  } = useAuthStore();
  const navigate = useNavigate();
  const location = useLocation();
  const recover = useMutation({
    mutationFn: (code: string) => recoverWithCode(code),
  });
  const loading = recover.isPending;
  const error = recover.error ? recoveryCodeErrorMessage(recover.error) : null;

  const [showTimeoutModal, setShowTimeoutModal] = useState(false);

  const { control, handleSubmit, reset, resetField, formState } =
    useForm<MfaRecoverFormValues>({
      resolver: zodResolver(mfaRecoverSchema),
      mode: "onTouched",
      defaultValues: { recoveryCode: "" },
    });

  const inSignIn = !!mfaToken || !!token;

  useEffect(() => {
    if (!inSignIn) {
      void navigate("/login");
    }
  }, [inSignIn, navigate]);

  if (!inSignIn) {
    return null;
  }

  const onSubmit = async (values: MfaRecoverFormValues) => {
    try {
      await recover.mutateAsync(values.recoveryCode);
      reset();
      setShowTimeoutModal(true);
    } catch {
      resetField("recoveryCode");
    }
  };

  const handleFormSubmit = (e: SubmitEvent) => {
    void handleSubmit(onSubmit)(e);
  };

  const handleDisableMfa = async () => {
    await recoveryDisableMfa({ throwOnError: true });
    updateMfaStatus(false);
    setShowTimeoutModal(false);
    void navigate(
      resolvePostLoginRedirect(new URLSearchParams(location.search)),
    );
  };

  const handleCloseModal = () => {
    setShowTimeoutModal(false);
    useAuthStore.setState({ mfaRecoveryExpiry: null });
    void navigate(
      resolvePostLoginRedirect(new URLSearchParams(location.search)),
    );
  };

  return (
    <>
      <ScreenIntro
        eyebrow="Two-factor"
        title="Recover Your Account"
        lead={
          <>
            Enter one of your recovery codes
            {user && (
              <>
                {" "}
                for{" "}
                <span className="font-semibold text-text-primary">{user}</span>
              </>
            )}
            . Each code works once. After using one, you have a 10-minute window
            to disable MFA if you no longer have your authenticator.
          </>
        }
      />

      <form onSubmit={handleFormSubmit} className="space-y-6">
        {error && <Callout variant="error">{error}</Callout>}

        <FormInputField<MfaRecoverFormValues>
          id="recovery-code"
          label="Recovery Code"
          name="recoveryCode"
          control={control}
          variant="mono"
          placeholder="Enter recovery code"
          hint="You received 6 recovery codes when you enabled MFA."
        />

        <AuthActions
          primary={
            <Button
              variant="warning"
              size="lg"
              fullWidth
              type="submit"
              loading={loading}
              disabled={!formState.isValid}
            >
              {loading ? "Recovering..." : "Recover Account"}
            </Button>
          }
          links={[
            {
              label: "Back to verification",
              to: `/mfa-login${location.search}`,
            },
            {
              label: "Lost the codes? Reset by email",
              to: "/mfa-reset-request",
            },
          ]}
        />
      </form>

      {showTimeoutModal && mfaRecoveryExpiry && (
        <MfaRecoveryTimeoutModal
          open={showTimeoutModal}
          expiresAt={mfaRecoveryExpiry}
          onClose={handleCloseModal}
          onDisable={handleDisableMfa}
        />
      )}
    </>
  );
}
