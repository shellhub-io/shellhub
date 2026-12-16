import { useState } from "react";
import { useParams } from "react-router-dom";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Button, Callout } from "@shellhub/design-system/primitives";
import {
  allowMcpConsentRequestMutation,
  denyMcpConsentRequestMutation,
  getMcpConsentRequestOptions,
} from "@/client";
import { isSdkError } from "@/api/errors";
import { useNamespaces } from "@/hooks/useNamespaceRequests";
import { useSignOut } from "@/hooks/useSignOut";
import { useAuthStore } from "@/stores/authStore";
import { clientDisplayName, isolate } from "@/utils/bidi";
import AuthActions from "@/components/auth/AuthActions";
import CheckboxField from "@/components/common/fields/CheckboxField";
import ScreenIntro from "@/components/layout/ScreenIntro";

const MAX_NAMESPACES = 50;

const LAPSED =
  "This request lapsed or was already answered. Start again from the AI client.";

function refusal(err: unknown): string {
  if (!isSdkError(err)) return "Something went wrong. Please try again.";

  switch (err.status) {
    case 404:
      return LAPSED;
    case 403:
      return "A support session cannot connect an AI client to this account.";
    case 400:
      return "Pick at least one namespace you are a member of.";
    default:
      return "Something went wrong. Please try again.";
  }
}

function needsSignIn(err: unknown): boolean {
  return isSdkError(err) && err.status === 428;
}

function Decide({ id }: { id: string }) {
  const tenant = useAuthStore((s) => s.tenant);
  const request = useQuery(getMcpConsentRequestOptions({ path: { id } }));
  const { namespaces, isLoading: loadingNamespaces } = useNamespaces();
  const [ticked, setTicked] = useState<Set<string> | null>(null);
  const { signOut } = useSignOut(`/authorize/${id}`);

  const allow = useMutation({
    ...allowMcpConsentRequestMutation(),
    onSuccess: (decision) => window.location.assign(decision.redirect_uri),
  });
  const deny = useMutation({
    ...denyMcpConsentRequestMutation(),
    onSuccess: (decision) => window.location.assign(decision.redirect_uri),
  });

  if (request.isError) {
    return (
      <>
        <ScreenIntro eyebrow="AI client" title="Connect an AI client" />
        <Callout variant="error">{refusal(request.error)}</Callout>
      </>
    );
  }

  if (request.isLoading || loadingNamespaces || !request.data) {
    return <ScreenIntro eyebrow="AI client" title="Connect an AI client" />;
  }

  const { client_name: clientName, client_host: clientHost, reauth } =
    request.data;
  const name = clientDisplayName(clientName);

  const defaultTicked =
    namespaces.length === 1
      ? [namespaces[0].tenant_id]
      : namespaces.filter((ns) => ns.tenant_id === tenant).map((ns) => ns.tenant_id);
  const chosen = ticked ?? new Set(defaultTicked);

  const toggle = (tenantId: string, next: boolean) => {
    const updated = new Set(chosen);
    if (next) updated.add(tenantId);
    else updated.delete(tenantId);
    setTicked(updated);
  };

  const busy = allow.isPending || deny.isPending || allow.isSuccess || deny.isSuccess;
  const signInAgain = needsSignIn(allow.error);
  const failure = allow.isError && !signInAgain
    ? refusal(allow.error)
    : deny.isError
      ? refusal(deny.error)
      : "";

  return (
    <>
      <ScreenIntro
        eyebrow="AI client"
        title={`Connect ${isolate(name)}`}
        lead={
          <>
            <bdi>{name}</bdi>, at <bdi>{clientHost}</bdi>, asks to act as you in
            ShellHub: to read and manage devices and to run commands on them,
            within what your role and the access policies allow.
          </>
        }
      />
      <div className="space-y-6">
        {reauth && !signInAgain && (
          <Callout variant="info">
            An access policy asks for a fresh sign-in before this client opens a
            session. You may be asked to sign in again.
          </Callout>
        )}
        {signInAgain && (
          <Callout variant="warning">
            Sign in again to connect <bdi>{name}</bdi>. You come back here
            once you have.
          </Callout>
        )}
        {failure && <Callout variant="error">{failure}</Callout>}
        <fieldset className="space-y-3">
          <legend className="text-sm font-medium text-text-primary mb-2">
            Namespaces it may act in
          </legend>
          {namespaces.length === 0 && (
            <p className="text-sm text-text-muted">
              You are not a member of any namespace yet.
            </p>
          )}
          {namespaces.map((ns) => (
            <CheckboxField
              key={ns.tenant_id}
              id={`namespace-${ns.tenant_id}`}
              label={ns.name}
              checked={chosen.has(ns.tenant_id)}
              disabled={busy}
              onChange={(next) => toggle(ns.tenant_id, next)}
            />
          ))}
        </fieldset>
        <AuthActions
          primary={
            signInAgain ? (
              <Button size="lg" fullWidth onClick={signOut}>
                Sign in again
              </Button>
            ) : (
              <Button
                size="lg"
                fullWidth
                loading={allow.isPending}
                disabled={
                  busy || chosen.size === 0 || chosen.size > MAX_NAMESPACES
                }
                onClick={() =>
                  allow.mutate({
                    path: { id },
                    body: { namespaces: [...chosen] },
                  })
                }
              >
                Allow
              </Button>
            )
          }
          links={[
            {
              label: "Deny",
              onClick: () => deny.mutate({ path: { id } }),
              disabled: busy,
            },
          ]}
        />
      </div>
    </>
  );
}

/**
 * Where an AI client sends the person to connect it to ShellHub over the MCP endpoint's OAuth
 * sign-in, mounted behind ProtectedRoute. It shows the client and the host it returns to, lets the
 * person tick the namespaces it may act in, and on allow or deny sends the browser back to the
 * client. A request that asks for a fresher sign-in than the session holds is answered with a
 * sign-in and a return.
 */
export default function AuthorizeClient() {
  const { id = "" } = useParams();

  return <Decide id={id} />;
}
