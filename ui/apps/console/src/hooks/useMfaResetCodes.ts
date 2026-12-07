import { mfaResetCodesRejectedMessage } from "@/stores/authErrors";
import { useCompleteMfaReset } from "@/hooks/useUserRequests";
import { useOtpInput } from "@/hooks/useOtpInput";

/**
 * MfaResetCodes is what a page passes from useMfaResetCodes to MfaResetCodesForm: the two code
 * inputs otpMain and otpRecovery, loading while the request is in flight, error holding the
 * codes-rejected message after a failure or null, and submit, which sends both codes for a reset
 * target.
 */
export type MfaResetCodes = ReturnType<typeof useMfaResetCodes>;

/**
 * useMfaResetCodes holds the two five-cell codes from the MFA reset emails and the request that
 * sends them. A page calls it before its guard, so the entered codes survive while the guard
 * hides the form, for example when history moves to an entry without a reset target and back.
 * submit sends both codes for resetTarget only when both are complete. Any request failure sets
 * error to the codes-rejected message and clears both codes. Success behaves as
 * useCompleteMfaReset describes.
 */
export function useMfaResetCodes() {
  const reset = useCompleteMfaReset();
  const otpMain = useOtpInput(5, true);
  const otpRecovery = useOtpInput(5, true);

  const submit = (resetTarget: string) => {
    if (!otpMain.isComplete || !otpRecovery.isComplete) return;

    reset.mutate(
      {
        path: { "user-id": resetTarget },
        body: {
          main_email_code: otpMain.getValue(),
          recovery_email_code: otpRecovery.getValue(),
        },
      },
      {
        onError: () => {
          otpMain.reset();
          otpRecovery.reset();
        },
      },
    );
  };

  return {
    otpMain,
    otpRecovery,
    loading: reset.isPending,
    error: reset.error ? mfaResetCodesRejectedMessage : null,
    submit,
  };
}
