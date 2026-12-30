import { Link } from "react-router-dom";
import { useSignOut } from "@/hooks/useSignOut";

/**
 * The ways out of a QuietScreen for someone signed in who has no console to go to yet.
 */
export default function AccountFooter() {
  const { signOut } = useSignOut();

  return (
    <div className="flex justify-center gap-6 text-sm text-text-muted">
      <Link to="/account/profile" className="hover:text-text-primary">
        Account
      </Link>
      <Link to="/preferences/appearance" className="hover:text-text-primary">
        Preferences
      </Link>
      <button
        type="button"
        onClick={() => signOut()}
        className="hover:text-text-primary"
      >
        Sign out
      </button>
    </div>
  );
}
