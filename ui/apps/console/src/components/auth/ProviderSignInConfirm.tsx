import { Button } from "@shellhub/design-system/primitives";
import ScreenIntro from "@/components/layout/ScreenIntro";
import AuthActions from "@/components/auth/AuthActions";

/**
 * Shows who a sign-in through an identity provider signs in as before the console collects it,
 * since the provider may reuse a session already open in the browser without asking anything.
 * Continue collects it; the other way out drops it and signs the browser out of the provider.
 */
export default function ProviderSignInConfirm({
  name,
  email,
  provider,
  onContinue,
  onSwitch,
}: {
  name: string;
  email: string;
  provider: string;
  onContinue: () => void;
  onSwitch: () => void;
}) {
  const through = provider || "your identity provider";

  return (
    <>
      <ScreenIntro
        eyebrow="Sign in"
        title={`Continue as ${name || email}?`}
        lead={`${through} signed you in as ${email}.`}
      />
      <AuthActions
        primary={
          <Button variant="primary" size="lg" fullWidth onClick={onContinue}>
            Continue
          </Button>
        }
        links={[{ label: "Not you? Use another account", onClick: onSwitch }]}
      />
    </>
  );
}
