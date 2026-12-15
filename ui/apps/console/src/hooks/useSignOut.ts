import { useNavigate } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import { useSignOutStore } from "@/stores/signOutStore";
import { providerSignOut } from "@/utils/providerSignOut";
import {
  clearSignInReturn,
  setSignInReturn,
  signInPath,
} from "@/utils/navigation";

/**
 * Signs out of ShellHub. A session that came through an identity provider with a sign-out of its
 * own first asks, through the SignOutHost the app renders, whether to sign out of the provider
 * too; any other goes straight to the sign-in page. With returnTo, a page to switch accounts
 * from, the next sign-in lands there, kept across the provider's sign-out too. finish ends the
 * session, sending the browser to the provider's sign-out when given one.
 */
export function useSignOut(returnTo?: string) {
  const navigate = useNavigate();

  const finish = (upstream?: string) => {
    const target = useSignOutStore.getState().returnTo ?? returnTo ?? null;
    useSignOutStore.getState().dismiss();
    if (upstream) {
      useAuthStore.getState().logout();
      if (target) setSignInReturn(target, "provider");
      else clearSignInReturn("provider");
      window.location.assign(upstream);
    } else {
      void navigate(signInPath(target), { state: { signOut: true } });
    }
  };

  const signOut = () => {
    void providerSignOut(useAuthStore.getState().providerSignIn).then(
      (offer) => {
        if (offer) useSignOutStore.getState().ask(offer, returnTo ?? null);
        else finish();
      },
    );
  };

  return { signOut, finish };
}
