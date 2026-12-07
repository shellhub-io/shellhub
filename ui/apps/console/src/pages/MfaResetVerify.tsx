import { Navigate, useLocation } from "react-router-dom";
import ScreenIntro from "@/components/layout/ScreenIntro";
import MfaResetCodesForm from "@/components/mfa/MfaResetCodesForm";
import { useMfaResetCodes } from "@/hooks/useMfaResetCodes";

/**
 * Verifies the codes from the two MFA reset emails. The reset request's token and the identifier
 * it was made for arrive as route state from the request page; without them the page sends the
 * user back to recovery.
 */
export default function MfaResetVerify() {
  const { token, identifier } =
    (useLocation().state as { token?: string; identifier?: string } | null) ??
    {};
  const codes = useMfaResetCodes();

  if (!token || !identifier) {
    return <Navigate to="/mfa-recover" replace />;
  }

  return (
    <>
      <ScreenIntro
        eyebrow="Two-factor"
        title="Enter Verification Codes"
        lead={`Check both email addresses for ${identifier} and enter the codes below. Both are required, and they expire after 24 hours.`}
      />

      <MfaResetCodesForm
        codes={codes}
        resetTarget={token}
        submitLabel="Verify and Reset MFA"
        links={[{ label: "Resend codes", to: "/mfa-reset-request" }]}
      />
    </>
  );
}
