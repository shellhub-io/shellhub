import { useSearchParams, Link } from "react-router-dom";
import { Button } from "@shellhub/design-system/primitives";
import AuthActions from "@/components/auth/AuthActions";
import ScreenIntro from "@/components/layout/ScreenIntro";
import MfaResetCodesForm from "@/components/mfa/MfaResetCodesForm";
import { useMfaResetCodes } from "@/hooks/useMfaResetCodes";

/**
 * The last step of an MFA reset, reached from the emailed link. The reset signs no one in, so it
 * ends on the sign-in page.
 */
export default function MfaResetComplete() {
  const [searchParams] = useSearchParams();
  const userId = searchParams.get("id");
  const codes = useMfaResetCodes();

  if (!userId) {
    return (
      <>
        <ScreenIntro
          eyebrow="Two-factor"
          title="Invalid Reset Link"
          lead="This reset link is invalid or has expired. Please request a new one."
        />
        <AuthActions
          primary={
            <Button as={Link} to="/mfa-reset-request" size="lg" fullWidth>
              Request a new reset link
            </Button>
          }
          links={[{ label: "Back to sign in", to: "/login" }]}
        />
      </>
    );
  }

  return (
    <>
      <ScreenIntro
        eyebrow="Two-factor"
        title="Enter Verification Codes"
        lead="Enter the codes from both emails to complete the MFA reset. Both are required to prove ownership of your account's email addresses, and they expire after 24 hours."
      />

      <MfaResetCodesForm
        codes={codes}
        resetTarget={userId}
        submitLabel="Reset MFA"
        links={[{ label: "Back to sign in", to: "/login" }]}
      />
    </>
  );
}
