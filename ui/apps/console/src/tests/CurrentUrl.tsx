import { useLocation } from "react-router-dom";

/**
 * Shows the router's current path and query string in an output labelled URL, so a test can assert
 * where a navigation ended up by role.
 */
export function CurrentUrl() {
  const { pathname, search } = useLocation();

  return <output aria-label="URL">{pathname + search}</output>;
}

/**
 * Shows, in an output labelled "Sign-out handed over", whether the navigation that reached the
 * current page handed it the end of the session, as a sign-out hands it to the sign-in page.
 */
export function SignOutHandedOver() {
  const state: unknown = useLocation().state;
  const handed =
    typeof state === "object" &&
    state !== null &&
    "signOut" in state &&
    state.signOut === true;

  return <output aria-label="Sign-out handed over">{String(handed)}</output>;
}
