import { Outlet, Navigate, useLocation } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import { hasUsableToken } from "@/utils/authToken";
import { signInPathFrom } from "@/utils/navigation";
import ErrorBoundary from "./ErrorBoundary";

/**
 * Gates a route on a session token that has not expired, sending anyone else to the sign-in screen,
 * which returns to the page they asked for once they sign in.
 */
export default function ProtectedRoute() {
  const token = useAuthStore((s) => s.token);
  const { pathname, search } = useLocation();

  if (!hasUsableToken(token)) {
    return <Navigate to={signInPathFrom(pathname, search)} replace />;
  }

  return (
    <ErrorBoundary>
      <Outlet />
    </ErrorBoundary>
  );
}
