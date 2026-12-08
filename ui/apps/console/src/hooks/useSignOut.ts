import { useNavigate } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import { useSignOutStore } from "@/stores/signOutStore";
import { providerSignOut } from "@/utils/providerSignOut";

/**
 * Signs out of ShellHub. A session that came through an identity provider with a sign-out of its
 * own first asks, through the SignOutHost every signed-in page renders, whether to sign out of the provider too; any
 * other goes straight to the sign-in page. finish ends the session, sending the browser to the
 * provider's sign-out when given one.
 */
export function useSignOut() {
  const navigate = useNavigate();

  const finish = (upstream?: string) => {
    useSignOutStore.getState().dismiss();
    useAuthStore.getState().logout();
    if (upstream) window.location.assign(upstream);
    else void navigate("/login");
  };

  const signOut = () => {
    void providerSignOut(useAuthStore.getState().providerSignIn).then(
      (offer) => {
        if (offer) useSignOutStore.getState().ask(offer);
        else finish();
      },
    );
  };

  return { signOut, finish };
}
