import {
  CheckCircleIcon,
  ArrowRightIcon,
  UserPlusIcon,
} from "@heroicons/react/24/outline";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button, Spinner, Callout } from "@shellhub/design-system/primitives";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ComponentType, SVGProps, useEffect, useState } from "react";
import { useForm } from "react-hook-form";
import { useNavigate, useSearchParams } from "react-router-dom";
import { apiErrorFields, apiErrorMessage } from "@/api/errors";
import {
  acceptInviteMutation,
  registerUserMutation,
  resolveInvitationOptions,
} from "@/client";
import AuthActions from "@/components/auth/AuthActions";
import ConfirmDialog from "@/components/common/ConfirmDialog";
import {
  FormInputField,
  FormPasswordField,
} from "@/components/common/fields/rhf";
import ScreenIntro from "@/components/layout/ScreenIntro";
import { features } from "@/edition";
import {
  useInvalidateByIds,
  NAMESPACE_QUERIES,
} from "@/hooks/useInvalidateQueries";
import { useSwitchNamespace } from "@/hooks/useNamespaceRequests";
import { useSignOut } from "@/hooks/useSignOut";
import { useAuthStore } from "@/stores/authStore";
import { rememberConfirmationPassword } from "@/utils/confirmationPassword";
import { inviteSchema, type InviteFormValues } from "./setup/schemas";

type Branch =
  | "loading"
  | "missing-params"
  | "error"
  | "wrong-user"
  | "sign-up"
  | "pending-approval"
  | "joined"
  | "accept";

type PostAction =
  | { kind: "pending-approval" }
  | { kind: "joined"; token?: string };

/**
 * The page an invitation link lands on. It works signed out as well as in: an invitation may
 * arrive before the account exists, so this leads to sign-up and back rather than refusing.
 * Accepting sends the link's code, which the server requires. On Cloud a sign-up from the link
 * still confirms its email, so it continues on the confirmation page.
 */
export default function AcceptInvite() {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const authToken = useAuthStore((s) => s.token);
  const authUserId = useAuthStore((s) => s.userId);
  const authEmail = useAuthStore((s) => s.email);
  const loginWithToken = useAuthStore((s) => s.loginWithToken);

  const invite = searchParams.get("invite") ?? "";

  const invalidateMemberships = useInvalidateByIds(
    ...NAMESPACE_QUERIES,
    "getMembershipInvitationList",
  );
  const acceptInvite = useMutation({
    ...acceptInviteMutation(),
    onSuccess: invalidateMemberships,
  });
  const switchNamespace = useSwitchNamespace();

  const register = useMutation(registerUserMutation());

  const {
    data: invitation,
    isLoading,
    isError,
  } = useQuery({
    ...resolveInvitationOptions({ query: { invite } }),
    enabled: !!invite,
    retry: false,
    staleTime: Infinity,
  });
  const resolved =
    invitation?.tenant_id && invitation.user_id && invitation.status
      ? {
          tenantId: invitation.tenant_id,
          userId: invitation.user_id,
          email: invitation.email ?? "",
          status: invitation.status,
        }
      : null;

  const tenant = resolved?.tenantId ?? "";
  const inviteEmail = resolved?.email ?? "";

  const [postAction, setPostAction] = useState<PostAction | null>(null);
  const [showConfirm, setShowConfirm] = useState(false);
  const [error, setError] = useState("");

  const { control, handleSubmit } = useForm<InviteFormValues>({
    resolver: zodResolver(inviteSchema),
    mode: "onTouched",
    defaultValues: {
      name: "",
      username: "",
      password: "",
      confirmPassword: "",
    },
  });

  const needsLogin =
    !authToken &&
    !postAction &&
    !!resolved &&
    (resolved.status === "not-confirmed" || resolved.status === "confirmed");

  useEffect(() => {
    if (!needsLogin) return;
    const redirectTarget = `/accept-invite?invite=${encodeURIComponent(invite)}`;
    void navigate(`/login?redirect=${encodeURIComponent(redirectTarget)}`);
  }, [needsLogin, invite, navigate]);

  const branch: Branch = (() => {
    if (postAction) return postAction.kind;
    if (!invite) return "missing-params";
    if (isLoading || needsLogin) return "loading";
    if (isError || !resolved) return "error";

    if (authToken) {
      return authUserId === resolved.userId ? "accept" : "wrong-user";
    }

    if (resolved.status === "invited") return "sign-up";

    return "error";
  })();

  const handleSignUp = async (values: InviteFormValues) => {
    setError("");

    let token: string | undefined;
    try {
      const auth = await register.mutateAsync({
        body: {
          name: values.name,
          username: values.username,
          email: inviteEmail,
          password: values.password,
          email_marketing: false,
          sig: invite,
        },
      });
      token = auth?.token;
    } catch (err: unknown) {
      setError(
        Object.keys(apiErrorFields(err)).length > 0
          ? "That username or email is already in use. Try a different username."
          : apiErrorMessage(err),
      );
      return;
    }

    if (token) {
      setPostAction({ kind: "joined", token });
      return;
    }

    if (features().selfService) {
      rememberConfirmationPassword(inviteEmail, values.password);
      const confirm = new URLSearchParams({ identifier: inviteEmail });
      void navigate(`/confirm-account?${confirm.toString()}`);
      return;
    }

    setPostAction({ kind: "pending-approval" });
  };

  const handleAccept = async () => {
    if (!tenant || !authToken) return;
    setError("");
    try {
      await acceptInvite.mutateAsync({
        path: { tenant },
        body: { code: invite },
      });
      setShowConfirm(false);
      setPostAction({ kind: "joined" });
    } catch {
      setError("Failed to accept the invitation. Please try again.");
    }
  };

  const handleEnterNamespace = async () => {
    setError("");
    try {
      if (postAction?.kind === "joined" && postAction.token) {
        await loginWithToken(postAction.token);
      }

      await switchNamespace.mutateAsync({
        tenantId: tenant,
        redirectTo: "/dashboard",
      });
    } catch {
      setError("Couldn't open the namespace. Please try again.");
    }
  };

  const { signOut: handleSignOut } = useSignOut(
    `/accept-invite?${searchParams.toString()}`,
  );

  const messages: Partial<Record<Branch, InvitationMessageProps>> = {
    "missing-params": {
      title: "Invalid Invitation",
      description:
        "This invitation link is missing its code. Please use the link from the original email.",
    },
    error: {
      title: "Invitation Unavailable",
      description:
        "This invitation is invalid or has expired. Please ask the sender for a new one.",
    },
    "wrong-user": {
      title: "Different Account Signed In",
      description: (
        <>
          <span>You're signed in as </span>
          <span className="font-medium text-text-primary font-mono">
            {authEmail ?? "another account"}
          </span>
          <span>
            . Sign out and use the account this invitation was sent to.
          </span>
        </>
      ),
      action: { label: "Sign Out", onClick: handleSignOut },
    },
    "sign-up": {
      title: "You've been invited",
      descriptionId: "invite-email-hint",
      description: (
        <>
          <span>Set up your account to join. You're joining as </span>
          <span className="font-medium text-text-primary font-mono">
            {inviteEmail || "your email"}
          </span>
          <span>.</span>
        </>
      ),
      children: (
        <>
          <ErrorCallout message={error} />

          <form
            onSubmit={(e) => void handleSubmit(handleSignUp)(e)}
            className="space-y-4"
            aria-label="Complete your account"
            aria-describedby="invite-email-hint"
          >
            <FormInputField<InviteFormValues>
              id="invite-name"
              label="Name"
              name="name"
              control={control}
              placeholder="Your name"
              autoComplete="name"
            />
            <FormInputField<InviteFormValues>
              id="invite-username"
              label="Username"
              name="username"
              control={control}
              placeholder="username"
              autoComplete="username"
              autoCapitalize="none"
            />
            <FormPasswordField<InviteFormValues>
              id="invite-password"
              label="Password"
              name="password"
              control={control}
              autoComplete="new-password"
            />
            <FormPasswordField<InviteFormValues>
              id="invite-confirm-password"
              label="Confirm password"
              name="confirmPassword"
              control={control}
              autoComplete="new-password"
            />
            <Button
              type="submit"
              className="w-full"
              loading={register.isPending}
            >
              <span>Join Namespace</span>
            </Button>
          </form>
        </>
      ),
    },
    "pending-approval": {
      title: "Waiting for Approval",
      description:
        "Your account was created and is waiting for an administrator to approve it. You'll be able to sign in once it's approved.",
    },
    joined: {
      title: "You're in",
      description: (
        <>
          <span>Your account is now a member of the namespace</span>
          {inviteEmail ? (
            <>
              <span> as </span>
              <span className="font-medium text-text-primary font-mono">
                {inviteEmail}
              </span>
            </>
          ) : null}
          <span>.</span>
        </>
      ),
      action: {
        label: "Go to Dashboard",
        onClick: () => void handleEnterNamespace(),
        loading: switchNamespace.isPending,
      },
      children: (
        <>
          <ErrorCallout message={error} />
          {switchNamespace.isPending && (
            // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
            <p className="sr-only" role="status">
              Switching to namespace…
            </p>
          )}
        </>
      ),
    },
    accept: {
      title: "Namespace Invitation",
      description:
        "Accepting this invitation will add you to the namespace. You will be automatically switched to it after accepting.",
      action: {
        label: "Accept",
        onClick: () => setShowConfirm(true),
        icon: CheckCircleIcon,
      },
    },
  };

  const message = messages[branch];

  return (
    <>
      {branch === "loading" && (
        <div
          className="flex items-center gap-3 text-sm text-text-muted"
          // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
          role="status"
          aria-live="polite"
        >
          <Spinner />
          Checking invitation...
        </div>
      )}

      {message && <InvitationMessage {...message} />}

      <ConfirmDialog
        open={showConfirm}
        onClose={() => {
          setShowConfirm(false);
          setError("");
        }}
        onConfirm={handleAccept}
        icon={<UserPlusIcon />}
        title="Accept invitation"
        description="You join the namespace and switch to it right away."
        confirmLabel="Accept invitation"
        variant="primary"
        errorMessage={error || null}
      />
    </>
  );
}

function ErrorCallout({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <Callout variant="error" className="mb-4">
      {message}
    </Callout>
  );
}

interface InvitationActionProps {
  label: string;
  onClick: () => void;
  icon?: ComponentType<SVGProps<SVGSVGElement>>;
  loading?: boolean;
}

interface InvitationMessageProps {
  title: string;
  description: React.ReactNode;
  descriptionId?: string;
  action?: InvitationActionProps;
  children?: React.ReactNode;
}

function InvitationMessage({
  title,
  description,
  descriptionId,
  action,
  children,
}: InvitationMessageProps) {
  const backToSignIn = [{ label: "Back to sign in", to: "/login" }];

  return (
    <div>
      <ScreenIntro
        eyebrow="Invitation"
        title={title}
        lead={<span id={descriptionId}>{description}</span>}
      />
      {children}
      <AuthActions
        primary={action && <InvitationAction {...action} />}
        links={action ? undefined : backToSignIn}
      />
    </div>
  );
}

function InvitationAction({
  label,
  onClick,
  icon: ActionIcon,
  loading,
}: InvitationActionProps) {
  const iconProps = ActionIcon
    ? { icon: <ActionIcon className="w-4 h-4" strokeWidth={2} /> }
    : { iconRight: <ArrowRightIcon className="w-4 h-4" strokeWidth={2} /> };

  return (
    <Button
      onClick={onClick}
      size="lg"
      fullWidth
      loading={loading}
      {...iconProps}
    >
      {label}
    </Button>
  );
}
