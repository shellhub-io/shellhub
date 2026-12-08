import { Callout } from "@shellhub/design-system/primitives";
import PendingDeviceCallout from "@/components/auth/PendingDeviceCallout";
import { leaveForAnotherAccount } from "@/utils/providerAccountSwitch";
import { providerSignInFailure, type SsoLanding } from "@/utils/ssoLanding";

/**
 * The notices above the sign-in form: a notice another page handed over, the single sign-on
 * outcome the server sent the browser back with (landing), and errors. linking says an SSO
 * sign-in's email matched an existing account, which localAllowed says whether its password can
 * link; one an identity provider left offers whoever is not its owner another account.
 */
export default function LoginNotices({
  notice,
  landing,
  linking,
  localAllowed,
  restartRefused,
  errors,
}: {
  notice?: string;
  landing: SsoLanding;
  linking: boolean;
  localAllowed: boolean;
  restartRefused: boolean;
  errors: (string | null)[];
}) {
  return (
    <div className="flex flex-col gap-3 mb-6 empty:hidden">
      <PendingDeviceCallout />
      {notice && <Callout variant="success">{notice}</Callout>}
      {landing.missingAssertions && (
        <Callout variant="error">
          The SSO configuration is incomplete due to missing required mappings.
          Please contact your administrator.
        </Callout>
      )}
      {restartRefused && (
        <Callout variant="error">
          Your identity provider keeps starting sign-ins ShellHub did not
          request. Use the SSO button to sign in.
        </Callout>
      )}
      {linking && !localAllowed && (
        <Callout variant="error">
          An account with your email already exists, and it can be linked to
          single sign-on only by signing in to it with its password, which this
          instance does not allow. Ask an administrator to turn on local sign-in
          while you link it.
        </Callout>
      )}
      {linking && localAllowed && (
        <Callout variant="info">
          An account with your email already exists. Sign in to it with its
          password to link it to single sign-on.
          {landing.via === "provider" && (
            <>
              {" "}
              <button
                type="button"
                className="underline underline-offset-2"
                onClick={leaveForAnotherAccount}
              >
                Not you? Use another account
              </button>
            </>
          )}
        </Callout>
      )}
      {landing.step === "signed_out" && (
        <Callout variant="info">
          You signed out of ShellHub and of your identity provider.
        </Callout>
      )}
      {landing.step === "switched" && (
        <Callout variant="info">
          {landing.upstreamKept
            ? "Sign out of your account at the identity provider in this browser, then sign in again with another one."
            : "You signed out of your identity provider. Sign in again with another account."}
        </Callout>
      )}
      {landing.error && (
        <Callout variant="error">
          {providerSignInFailure(landing.error)}
        </Callout>
      )}
      {errors.map(
        (error) =>
          error && (
            <Callout key={error} variant="error">
              {error}
            </Callout>
          ),
      )}
    </div>
  );
}
