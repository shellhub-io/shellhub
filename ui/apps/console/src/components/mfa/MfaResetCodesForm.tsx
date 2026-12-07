import type { FormEvent } from "react";
import { Button, Callout } from "@shellhub/design-system/primitives";
import type { MfaResetCodes } from "@/hooks/useMfaResetCodes";
import AuthActions, { type AuthLink } from "@/components/auth/AuthActions";
import OtpCells from "@/components/mfa/OtpCells";

interface MfaResetCodesFormProps {
  codes: MfaResetCodes;
  resetTarget: string;
  submitLabel: string;
  links: AuthLink[];
}

/**
 * MfaResetCodesForm renders the two five-cell codes from the MFA reset emails, one from the main
 * address and one from the recovery address, and submits them for resetTarget. resetTarget is the
 * API's user-id path parameter: the user ID from the emailed reset link, or the opaque token the
 * reset request returned. The state comes from useMfaResetCodes in the page, so it outlives this
 * form. Any request failure shows the error callout and clears both codes.
 */
export default function MfaResetCodesForm({
  codes,
  resetTarget,
  submitLabel,
  links,
}: MfaResetCodesFormProps) {
  const { otpMain, otpRecovery, loading, error, submit } = codes;

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    submit(resetTarget);
  };

  return (
    <form onSubmit={handleSubmit} className="space-y-6">
      {error && <Callout variant="error">{error}</Callout>}

      <OtpCells
        otp={otpMain}
        label="Main Email Code"
        hint="Code sent to your main email address"
      />

      <OtpCells
        otp={otpRecovery}
        label="Recovery Email Code"
        hint="Code sent to your recovery email address"
      />

      <AuthActions
        primary={
          <Button
            variant="primary"
            size="lg"
            fullWidth
            type="submit"
            loading={loading}
            disabled={!otpMain.isComplete || !otpRecovery.isComplete || loading}
          >
            {loading ? "Verifying..." : submitLabel}
          </Button>
        }
        links={links}
      />
    </form>
  );
}
