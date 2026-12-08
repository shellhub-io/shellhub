import { useState } from "react";
import { ArrowRightStartOnRectangleIcon } from "@heroicons/react/24/outline";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import CheckboxField from "@/components/common/fields/CheckboxField";
import { useSignOut } from "@/hooks/useSignOut";
import { useSignOutStore } from "@/stores/signOutStore";

/**
 * Asks whether a session that came through an identity provider should also sign out of it, for
 * every sign-out started with useSignOut. Signing out of ShellHub is the action; signing out of
 * the provider is an unticked option, and dismissing the dialog cancels the sign-out.
 */
export default function SignOutHost() {
  const offer = useSignOutStore((s) => s.offer);
  const dismiss = useSignOutStore((s) => s.dismiss);
  const { finish } = useSignOut();
  const [alsoProvider, setAlsoProvider] = useState(false);

  const close = () => {
    setAlsoProvider(false);
    dismiss();
  };

  return (
    <ConfirmDialog
      open={offer !== null}
      onClose={close}
      onConfirm={() => {
        const upstream = alsoProvider ? offer?.url : undefined;
        setAlsoProvider(false);
        finish(upstream);
      }}
      variant="primary"
      icon={<ArrowRightStartOnRectangleIcon className="w-5 h-5" />}
      title="Sign out of ShellHub?"
      description={`You signed in through ${offer?.provider ?? "an identity provider"}.`}
      confirmLabel="Sign out"
    >
      <CheckboxField
        id="sign-out-provider"
        checked={alsoProvider}
        onChange={setAlsoProvider}
        labelSize="sm"
        label={`Also sign out of ${offer?.provider ?? "the identity provider"} in this browser`}
        description="The next sign-in will ask for your credentials again. Useful on a shared computer."
      />
    </ConfirmDialog>
  );
}
