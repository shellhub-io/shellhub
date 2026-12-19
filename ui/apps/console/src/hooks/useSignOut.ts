import { useNavigate } from "react-router-dom";
import { deleteUserSession } from "@/client";
import { useAuthStore } from "@/stores/authStore";
import { useSignOutStore } from "@/stores/signOutStore";
import { hasUsableToken, tokenSessionId } from "@/utils/authToken";
import {
  clearSignInReturn,
  setSignInReturn,
  signInPath,
} from "@/utils/navigation";
import { providerSignOut } from "@/utils/providerSignOut";

function endServerSession() {
  const { token } = useAuthStore.getState();
  if (!hasUsableToken(token)) return;
  const sid = tokenSessionId(token);
  if (!sid) return;
  useAuthStore.setState({ signOutHandedOver: true });
  void deleteUserSession({
    path: { id: sid },
    headers: { Authorization: `Bearer ${token}` },
    keepalive: true,
    throwOnError: true,
  }).catch(() => undefined);
}

/**
 * Signs out of ShellHub. A session that came through an identity provider with a sign-out of its
 * own first asks, through the SignOutHost the app renders, whether to sign out of the provider
 * too; any other goes straight to the sign-in page. With returnTo, a page to switch accounts
 * from, the next sign-in lands there, kept across the provider's sign-out too. finish ends the
 * session: on the server first, when the token names one and has not expired, without waiting
 * for the answer or failing on it, then in the browser, sending it to the provider's sign-out
 * when given one.
 */
export function useSignOut(returnTo?: string) {
  const navigate = useNavigate();

  const finish = (upstream?: string) => {
    const target = useSignOutStore.getState().returnTo ?? returnTo ?? null;
    useSignOutStore.getState().dismiss();
    endServerSession();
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
