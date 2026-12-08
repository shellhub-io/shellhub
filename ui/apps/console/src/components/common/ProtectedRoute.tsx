import { Outlet, Navigate } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import SignOutHost from "@/components/layout/SignOutHost";
import ErrorBoundary from "./ErrorBoundary";

/**
 * Gates a route on being signed in, sending anyone else to the sign-in screen. Every signed-in
 * page, the first-run screens included, gets the sign-out dialog useSignOut opens.
 */
export default function ProtectedRoute() {
  const token = useAuthStore((s) => s.token);

  if (!token) {
    return <Navigate to="/login" replace />;
  }

  return (
    <ErrorBoundary>
      <Outlet />
      <SignOutHost />
    </ErrorBoundary>
  );
}
