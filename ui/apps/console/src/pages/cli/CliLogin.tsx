import { useMutation } from "@tanstack/react-query";
import { Navigate, useLocation, useSearchParams } from "react-router-dom";
import { Button, Callout } from "@shellhub/design-system/primitives";
import { createCliLoginCodeMutation } from "@/client";
import AuthActions from "@/components/auth/AuthActions";
import ScreenIntro from "@/components/layout/ScreenIntro";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useAuthStore } from "@/stores/authStore";
import { signInPath } from "@/utils/navigation";
import { cliCallbackURL, readCliLoginRequest } from "./cliLoginRequest";

/**
 * Where `shellhub login` sends the browser. A signed-out visitor goes to sign in and comes back.
 * A signed-in one sees which namespace the command line client would act in, and authorizing it
 * hands a one-time code to the client's loopback callback, which trades it for a token.
 */
export default function CliLogin() {
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const token = useAuthStore((s) => s.token);
  const username = useAuthStore((s) => s.username);
  const { namespace } = useCurrentNamespace();
  const request = readCliLoginRequest(searchParams);

  const issue = useMutation({
    ...createCliLoginCodeMutation(),
    onSuccess: (data) => {
      if (request) window.location.assign(cliCallbackURL(request, data.code));
    },
  });

  if (!token) {
    return (
      <Navigate to={signInPath(location.pathname + location.search)} replace />
    );
  }

  if (!request) {
    return (
      <>
        <ScreenIntro
          eyebrow="Command line"
          title="This link is incomplete"
          lead="Run shellhub login again and use the link it opens."
        />
      </>
    );
  }

  if (issue.isSuccess) {
    return (
      <ScreenIntro
        eyebrow="Command line"
        title="Signed in"
        lead="Return to your terminal. You can close this tab."
      />
    );
  }

  return (
    <>
      <ScreenIntro
        eyebrow="Command line"
        title="Sign in the shellhub client"
        lead={`The shellhub command on this computer will act as ${username ?? "you"} in ${namespace?.name ?? "this namespace"}.`}
      />
      <div className="space-y-6">
        {issue.isError && (
          <Callout variant="error">
            Failed to sign in the client. Run shellhub login again.
          </Callout>
        )}
        <AuthActions
          primary={
            <Button
              variant="primary"
              size="lg"
              fullWidth
              loading={issue.isPending}
              disabled={issue.isPending}
              onClick={() =>
                issue.mutate({ body: { challenge: request.challenge } })
              }
            >
              {issue.isPending ? "Signing in..." : "Sign in"}
            </Button>
          }
        />
      </div>
    </>
  );
}
