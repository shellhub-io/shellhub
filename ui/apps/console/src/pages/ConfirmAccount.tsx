import { Button, Callout } from "@shellhub/design-system/primitives";
import { useEffect, useRef, useState, type SubmitEvent } from "react";
import {
  Navigate,
  useLocation,
  useNavigate,
  useSearchParams,
} from "react-router-dom";
import { isSdkError } from "@/api/errors";
import AuthActions from "@/components/auth/AuthActions";
import CookieConsentBanner from "@/components/auth/CookieConsentBanner";
import LockoutCallouts from "@/components/auth/LockoutCallouts";
import PasswordField from "@/components/common/fields/PasswordField";
import ScreenIntro from "@/components/layout/ScreenIntro";
import OtpCells from "@/components/mfa/OtpCells";
import { useLockout } from "@/hooks/useLockout";
import { useOtpInput } from "@/hooks/useOtpInput";
import { useResendEmail } from "@/hooks/useResendEmail";
import { useAuthStore } from "@/stores/authStore";
import {
  confirmationPasswordFor,
  forgetConfirmationPassword,
} from "@/utils/confirmationPassword";
import {
  hasPendingDeviceCode,
  landingAfterSignIn,
  setPendingDeviceCode,
} from "@/utils/navigation";
import { parsePairingCode } from "@/utils/pairingCode";
import { reportSignUp } from "@/utils/tagManager";

const wrongCodeMessage =
  "This code is wrong, expired or already used, or the password is not the one this account was created with. If you already confirmed your email, sign in; otherwise check the latest email or resend it.";

/**
 * The page a new account confirms its email on. It exchanges the emailed code and the account's
 * password for a session, and offers the resend. The password is the one that sign-up, sign-in or
 * the invitation form just took, when this tab still remembers it. Otherwise the page asks for it,
 * so a person who is mailed the code of an account somebody else created cannot confirm it. A code
 * in the URL, from the email's button, takes the place of the six cells and waits for Confirm; a
 * reload does not carry it, because the page drops it from the URL on arrival. A device code in the
 * URL, from a sign-up that started on an accept-device link, becomes the pending one once the
 * account is confirmed, so the session lands on accepting that device. A refused code or password
 * leaves a device that sign-up left pending, since either may be a typo, and a refused link code
 * gives way to the cells. Arriving with sendCode in the route state, from a sign-in that found the
 * account pending, sends a code on arrival, since nothing else on that path has. A wrong code
 * clears the cells; too many failed attempts lock the form out with a countdown. On a console that
 * measures sign-ups it shows the cookie banner, and a confirmed account reports sign_up once the
 * visitor accepted cookies.
 */
export default function ConfirmAccount() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const identifier = searchParams.get("identifier") ?? "";
  const linkedCode = searchParams.get("code") ?? "";
  const linkedDevice = parsePairingCode(searchParams.get("device"));
  const location = useLocation();
  const sendCodeOnArrival =
    (location.state as { sendCode?: unknown } | null)?.sendCode === true;

  const confirmAccount = useAuthStore((s) => s.confirmAccount);
  const otp = useOtpInput(6);
  const [rememberedPassword] = useState(() =>
    confirmationPasswordFor(identifier),
  );
  const [typedPassword, setTypedPassword] = useState("");
  const password = rememberedPassword || typedPassword;
  const [codeFromLink, setCodeFromLink] = useState<string | null>(
    linkedCode || null,
  );
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [deviceWaiting] = useState(hasPendingDeviceCode);
  const {
    lockFrom,
    clearLockout,
    lockedOut,
    countdownDisplay,
    lockoutExpired,
  } = useLockout();
  const linkedCodeDropped = useRef(false);
  const codeSentOnArrival = useRef(false);

  const {
    handleResend,
    clearResendNotice,
    resendLoading,
    resendError,
    resendSuccess,
    resendCooldown,
  } = useResendEmail(identifier);

  const confirm = async (code: string) => {
    setConfirming(true);
    setError(null);
    clearLockout();
    clearResendNotice();
    try {
      const signedIn = await confirmAccount(identifier, code, password);
      forgetConfirmationPassword();
      reportSignUp("email");
      if (linkedDevice) setPendingDeviceCode(linkedDevice);
      if (signedIn) {
        void navigate(landingAfterSignIn("/dashboard"), { replace: true });
      } else {
        void navigate("/login", {
          replace: true,
          state: { notice: "Your email is confirmed. Sign in to continue." },
        });
      }
    } catch (err) {
      setConfirming(false);
      if (isSdkError(err) && err.status === 429) {
        lockFrom(err.headers);
        setError("Too many failed attempts. Please wait before trying again.");
        otp.reset();
      } else if (isSdkError(err) && err.status === 401) {
        setCodeFromLink(null);
        setError(wrongCodeMessage);
        otp.reset();
      } else {
        setError("Something went wrong. Please try again.");
      }
    }
  };

  const resend = async () => {
    const outcome = await handleResend();
    if (outcome === "sent") {
      setError((current) => (current === wrongCodeMessage ? null : current));
    }
  };

  useEffect(() => {
    if (!identifier || !sendCodeOnArrival || codeSentOnArrival.current) return;
    codeSentOnArrival.current = true;
    void navigate({ search: location.search }, { replace: true, state: null });
    void handleResend({ unprompted: true });
  });

  useEffect(() => {
    if (!identifier || !linkedCode || linkedCodeDropped.current) return;
    linkedCodeDropped.current = true;
    const kept = new URLSearchParams({ identifier });
    if (linkedDevice) kept.set("device", linkedDevice);
    void navigate({ search: `?${kept.toString()}` }, { replace: true });
  });

  if (!identifier) return <Navigate to="/login" replace />;

  const handleSubmit = (e: SubmitEvent) => {
    e.preventDefault();
    if (!password || confirming || lockedOut) return;
    if (codeFromLink) void confirm(codeFromLink);
    else if (otp.isComplete) void confirm(otp.getValue());
  };

  const destination = identifier.includes("@")
    ? identifier
    : `the email address of ${identifier}`;

  return (
    <>
      <CookieConsentBanner />
      <ScreenIntro
        eyebrow="Account"
        title="Confirm your email"
        lead={
          <>
            {codeFromLink
              ? "Enter the password you created this account with to confirm your email and sign in."
              : `We sent a six-digit code to ${destination}. Enter it below to confirm your email and sign in.`}
            {!rememberedPassword &&
              " If you did not create this account, do not confirm it. Reset its password from the sign-in page to make it yours."}
            {deviceWaiting &&
              " The link in the email works on any device, your phone included, and the device you are pairing keeps waiting."}
          </>
        }
      />

      <form onSubmit={handleSubmit} className="space-y-6">
        <div className="flex flex-col gap-3 empty:hidden">
          <LockoutCallouts
            error={error}
            countdownDisplay={countdownDisplay}
            lockoutExpired={lockoutExpired}
            expiredMessage="Your timeout has finished. You can try again."
          />
          {resendSuccess && (
            <Callout variant="success">
              We sent the code again. It may take a minute to arrive.
            </Callout>
          )}
          {resendError && <Callout variant="error">{resendError}</Callout>}
        </div>

        {!codeFromLink && (
          <OtpCells otp={otp} label="Confirmation code" size="lg" numeric />
        )}

        {!rememberedPassword && (
          <PasswordField
            id="confirm-account-password"
            label="Password"
            autoComplete="current-password"
            value={typedPassword}
            onChange={setTypedPassword}
          />
        )}

        <AuthActions
          primary={
            <Button
              size="lg"
              fullWidth
              type="submit"
              loading={confirming}
              disabled={
                lockedOut || !password || !(codeFromLink || otp.isComplete)
              }
            >
              {confirming ? "Confirming..." : "Confirm"}
            </Button>
          }
          links={[
            {
              label: resendLoading
                ? "Sending..."
                : resendCooldown > 0
                  ? `Resend Email (${resendCooldown}s)`
                  : "Resend Email",
              onClick: () => void resend(),
              disabled: resendLoading || resendCooldown > 0,
            },
            { label: "Back to sign in", to: "/login" },
          ]}
        />
      </form>
    </>
  );
}
