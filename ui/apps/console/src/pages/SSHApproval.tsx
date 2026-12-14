import { useState, useEffect, useRef } from "react";
import {
  useParams,
  useNavigate,
  useLocation,
  Navigate,
  Link,
} from "react-router-dom";
import {
  KeyIcon,
  CheckCircleIcon,
  XCircleIcon,
  ClockIcon,
  NoSymbolIcon,
  ArrowDownIcon,
  ArrowsRightLeftIcon,
  ArrowRightIcon,
  ArrowLeftIcon,
} from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import StatusMessage from "@/components/common/StatusMessage";
import BaseDialog from "@/components/common/BaseDialog";
import CopyButton from "@/components/common/CopyButton";
import InputField from "@/components/common/fields/InputField";
import OtpCells from "@/components/mfa/OtpCells";
import { isSdkError, lockoutMessage } from "@/api/errors";
import { webTerminalReauth, getSamlReauthUrl } from "@/client";
import { useOtpInput } from "@/hooks/useOtpInput";
import { useSSHApproval, ApprovalDetails } from "@/hooks/useSSHApproval";
import { useAuthStore } from "@/stores/authStore";
import { profileManagedBy } from "@/pages/account/managedBy";
import { useSignOut } from "@/hooks/useSignOut";
import {
  useNamespaces,
  useSwitchNamespace,
} from "@/hooks/useNamespaceRequests";
import { getInitials } from "@/utils/string";
import { formatDateFull } from "@/utils/date";

/**
 * The two approvals a native login can wait on. Both act on the identity — one
 * creates it, the other refreshes its re-auth window — so both open over the
 * identity list, and the terminal banner links straight to the right one.
 */
const LIST = "/ssh-identities";

const FLOWS = {
  new: {
    label: "Add SSH key",
    path: (code: string) => `${LIST}/new/${code}`,
  },
  confirm: {
    label: "Confirm SSH login",
    path: (code: string) => `${LIST}/confirm/${code}`,
  },
} as const;

type Flow = keyof typeof FLOWS;

/**
 * Modal for an SSH approval a member resolves in the console. For a login the
 * gateway holds open, a native client is shown a URL in its terminal and opens it
 * here, already signed in, so the question is not "was this you" but "which
 * account does this key become", and the screen leads with the account the key
 * attaches to. The same surface serves the re-auth, which creates nothing, and a
 * connection's request for its own SSH key, which attaches the key to the
 * connection rather than to the member allowing it.
 *
 * The web terminal mounts it inline over itself instead of routing to it, so the
 * code and the close handler can come in as props; on a route they come from the
 * URL.
 */
export default function SSHApproval({
  flow,
  code: codeProp,
  onClose,
  onDecided,
}: {
  flow: Flow;
  code?: string;
  onClose?: () => void;
  onDecided?: (confirmationCode: string) => void;
}) {
  const params = useParams<{ code: string }>();
  const navigate = useNavigate();
  const routed = codeProp === undefined;
  const code = codeProp ?? params.code ?? "";
  const {
    phase,
    details,
    secondsLeft,
    totalSeconds,
    confirm,
    reject,
    confirmationCode,
    setConfirmationCode,
    markConfirmed,
    deciding,
    actionError,
  } = useSSHApproval(code);

  const close = () => {
    if (onClose) {
      onClose();

      return;
    }

    void navigate(LIST);
  };

  const reauth = flow === "confirm";
  const copy = resultCopy(details);

  const decided = (confirmationCode: string | null) => {
    if (confirmationCode !== null && !routed) onDecided?.(confirmationCode);
  };

  const actual: Flow = details?.kind === "reauth" ? "confirm" : "new";
  if (routed && details && actual !== flow) {
    return <Navigate to={FLOWS[actual].path(code)} replace />;
  }

  return (
    <BaseDialog open onClose={close} size="md" aria-label={FLOWS[flow].label}>
      <div className="p-8">
        {phase === "loading" && <StatusMessage label="Loading request..." />}

        {phase === "pending" && details && (
          <PendingRequest
            details={details}
            code={code}
            showCode={routed}
            secondsLeft={secondsLeft}
            totalSeconds={totalSeconds}
            deciding={deciding}
            actionError={actionError}
            onConfirm={() => void confirm().then(decided)}
            onReject={() => void reject().then(decided)}
            onReauthed={(code) => {
              setConfirmationCode(code);
              markConfirmed();
              decided(code);
            }}
          />
        )}

        {phase === "confirmed" && (
          <ResultMessage
            tone="success"
            icon={<CheckCircleIcon className="w-7 h-7" strokeWidth={1.5} />}
            title={copy.confirmedTitle(reauth)}
            description={copy.confirmed(
              details,
              reauth,
              routed && Boolean(confirmationCode),
            )}
            action={<DoneButton onClick={close} />}
          >
            {routed && confirmationCode && (
              <CodeBlock label="Confirmation code" code={confirmationCode} />
            )}
          </ResultMessage>
        )}

        {phase === "rejected" && (
          <ResultMessage
            tone="error"
            icon={<NoSymbolIcon className="w-7 h-7" strokeWidth={1.5} />}
            title="Rejected"
            description={copy.rejected}
            action={<DoneButton onClick={close} />}
          />
        )}

        {phase === "expired" && (
          <ResultMessage
            tone="error"
            icon={<XCircleIcon className="w-7 h-7" strokeWidth={1.5} />}
            title="Request expired"
            description={copy.expired}
            action={<DoneButton onClick={close} />}
          />
        )}

        {phase === "error" && (
          <ResultMessage
            tone="error"
            icon={<XCircleIcon className="w-7 h-7" strokeWidth={1.5} />}
            title="Something went wrong"
            description="We couldn't load this request. Please try again."
            action={<DoneButton onClick={close} />}
          />
        )}
      </div>
    </BaseDialog>
  );
}

type ResultCopy = {
  confirmedTitle: (reauth: boolean) => string;
  confirmed: (
    details: ApprovalDetails | null,
    reauth: boolean,
    showsCode: boolean,
  ) => string;
  rejected: string;
  expired: string;
};

const LOGIN_COPY: ResultCopy = {
  confirmedTitle: (reauth) => (reauth ? "Re-authenticated" : "Approved"),
  confirmed: (details, reauth, showsCode) => {
    if (reauth) {
      const next = showsCode
        ? "Type this code at your terminal to continue the login."
        : "Your terminal can continue the login.";

      return next + reauthWindowSentence(details?.reauthPeriod ?? 0);
    }

    return showsCode
      ? "Type this code at your terminal. The key joins your SSH Identities once it does."
      : "The key joins your SSH Identities once your terminal continues the login.";
  },
  rejected: "The login won't go through. Nothing was changed.",
  expired:
    "This request is no longer valid. Start the SSH login again to get a new one.",
};

const CONNECTION_KEY_COPY: ResultCopy = {
  confirmedTitle: () => "Allowed",
  confirmed: (details) =>
    `${details?.apiKeyName || "The connection"} can sign in with this key now. Its access policies decide where.`,
  rejected: "The key was not added. Nothing was changed.",
  expired:
    "This request is no longer valid, or the connection it came from has expired. Ask the AI client to request the key again, or register a new connection if its own expired.",
};

function resultCopy(details: ApprovalDetails | null): ResultCopy {
  return details?.kind === "api-key" ? CONNECTION_KEY_COPY : LOGIN_COPY;
}

function DoneButton({ onClick }: { onClick: () => void }) {
  return (
    <Button variant="secondary" size="md" onClick={onClick}>
      Close
    </Button>
  );
}

function PendingRequest({
  details,
  code,
  showCode,
  secondsLeft,
  totalSeconds,
  deciding,
  actionError,
  onConfirm,
  onReject,
  onReauthed,
}: {
  details: ApprovalDetails;
  code: string;
  showCode: boolean;
  secondsLeft: number;
  totalSeconds: number;
  deciding: boolean;
  actionError: string;
  onConfirm: () => void;
  onReject: () => void;
  onReauthed: (confirmationCode: string) => void;
}) {
  const reauth = details.kind === "reauth";
  const [step, setStep] = useState<"review" | "verify">("review");
  const { elsewhere, currentName, switching, switchToTarget } =
    useNamespaceMismatch(details.namespace);
  const verifying = reauth && !elsewhere && step === "verify";

  if (verifying) {
    return (
      <div>
        <h2 className="text-lg font-semibold text-text-primary mb-2">
          Prove it&apos;s you
        </h2>
        <p className="text-sm text-text-secondary mb-5">
          The login on{" "}
          <span className="text-text-primary font-medium">
            {details.deviceName || "this device"}
          </span>{" "}
          as{" "}
          <span className="text-text-primary font-medium">
            {details.username}
          </span>{" "}
          goes through once you do.
        </p>

        <Countdown secondsLeft={secondsLeft} totalSeconds={totalSeconds} />

        <ReauthFactor
          fingerprint={details.fingerprint}
          approvalCode={details.code || code}
          onDone={onReauthed}
          onBack={() => setStep("review")}
        />
      </div>
    );
  }

  if (details.kind === "api-key") {
    return (
      <ConnectionKeyRequest
        details={details}
        secondsLeft={secondsLeft}
        totalSeconds={totalSeconds}
        deciding={deciding}
        actionError={actionError}
        onConfirm={onConfirm}
        onReject={onReject}
      />
    );
  }

  return (
    <div>
      <h2 className="text-lg font-semibold text-text-primary mb-2">
        {reauth
          ? "Re-authenticate to continue?"
          : "Add this SSH key to your identities?"}
      </h2>
      <p className="text-sm text-text-secondary leading-relaxed mb-5">
        {reauth
          ? `An access policy on ${details.deviceName || "this device"} asks you to re-authenticate before the login goes through.`
          : "The SSH login waiting in your terminal used a key ShellHub doesn't know yet."}
      </p>

      {!reauth && (
        <BindingCard
          details={details}
          elsewhere={elsewhere}
          currentName={currentName}
        />
      )}

      <p className="text-sm text-text-secondary leading-relaxed border-l-2 border-primary pl-3.5 mb-4">
        {reauth
          ? `This confirms the key, not just this login.${reauthWindowSentence(details.reauthPeriod)}`
          : "Next time you connect with this key, you won't be asked again. Revoke it anytime in SSH Identities."}
      </p>

      <details
        className="rounded-xl border border-border bg-black/20 mb-4"
        open={reauth}
      >
        <summary className="cursor-pointer list-none px-3.5 py-2 text-sm text-text-secondary hover:text-text-primary">
          Login details
        </summary>
        <dl className="px-3.5 pb-2.5">
          {showCode && (
            <SpecRow label="code" value={details.code || code} mono />
          )}
          <SpecRow label="source ip" value={details.ipAddress} />
          <SpecRow
            label="device / login"
            value={[details.deviceName, details.username]
              .filter(Boolean)
              .join(" / ")}
          />
          <SpecRow
            label="requested"
            value={formatDateFull(details.requestedAt)}
          />
        </dl>
      </details>

      <p className="text-xs text-text-muted leading-relaxed mb-5">
        If you didn't start this login, reject it.
      </p>

      {actionError && (
        <p className="text-sm text-accent-red mb-4 animate-shake" role="alert">
          {actionError}
        </p>
      )}

      <Countdown secondsLeft={secondsLeft} totalSeconds={totalSeconds} />

      <div className="flex justify-end gap-2">
        <Button
          variant="ghost"
          size="md"
          disabled={deciding}
          icon={<NoSymbolIcon className="w-4 h-4" strokeWidth={2} />}
          onClick={onReject}
        >
          Reject
        </Button>
        {elsewhere ? (
          <Button
            variant="primary"
            size="md"
            loading={switching}
            icon={<ArrowsRightLeftIcon className="w-4 h-4" strokeWidth={2} />}
            onClick={switchToTarget}
          >
            Switch to {details.namespace}
          </Button>
        ) : reauth ? (
          <Button
            variant="primary"
            size="md"
            icon={<ArrowRightIcon className="w-4 h-4" strokeWidth={2} />}
            onClick={() => setStep("verify")}
          >
            Continue
          </Button>
        ) : (
          <Button
            variant="primary"
            size="md"
            loading={deciding}
            icon={<CheckCircleIcon className="w-4 h-4" strokeWidth={2} />}
            onClick={onConfirm}
          >
            Add key
          </Button>
        )}
      </div>
    </div>
  );
}

function ConnectionKeyRequest({
  details,
  secondsLeft,
  totalSeconds,
  deciding,
  actionError,
  onConfirm,
  onReject,
}: {
  details: ApprovalDetails;
  secondsLeft: number;
  totalSeconds: number;
  deciding: boolean;
  actionError: string;
  onConfirm: () => void;
  onReject: () => void;
}) {
  return (
    <div>
      <h2 className="text-lg font-semibold text-text-primary mb-2">
        Let the connection {details.apiKeyName} sign in to devices with this
        key?
      </h2>
      <p className="text-sm text-text-secondary leading-relaxed mb-5">
        The AI client using this connection asked to add an SSH key. It signs
        in as the connection, never as you, and only where the connection&apos;s
        access policies allow.
      </p>

      <dl className="rounded-xl border border-border bg-black/20 px-3.5 py-2.5 mb-4">
        <SpecRow label="key" value={details.fingerprint} mono />
        <SpecRow label="source ip" value={details.ipAddress} />
        <SpecRow label="requested" value={formatDateFull(details.requestedAt)} />
      </dl>

      <p className="text-xs text-text-muted leading-relaxed mb-5">
        If you did not ask the AI client to run commands, reject it.
      </p>

      {actionError && (
        <p className="text-sm text-accent-red mb-4 animate-shake" role="alert">
          {actionError}
        </p>
      )}

      <Countdown secondsLeft={secondsLeft} totalSeconds={totalSeconds} />

      <div className="flex justify-end gap-2">
        <Button
          variant="ghost"
          size="md"
          disabled={deciding}
          icon={<NoSymbolIcon className="w-4 h-4" strokeWidth={2} />}
          onClick={onReject}
        >
          Reject
        </Button>
        <Button
          variant="primary"
          size="md"
          loading={deciding}
          icon={<CheckCircleIcon className="w-4 h-4" strokeWidth={2} />}
          onClick={onConfirm}
        >
          Allow key
        </Button>
      </div>
    </div>
  );
}

function Countdown({
  secondsLeft,
  totalSeconds,
}: {
  secondsLeft: number;
  totalSeconds: number;
}) {
  return (
    <>
      <div className="flex items-center gap-1.5 text-2xs font-mono text-text-muted">
        <ClockIcon className="w-3.5 h-3.5" strokeWidth={1.5} />
        Expires in {secondsLeft}s
      </div>
      <div className="h-0.5 mt-2 mb-5 rounded-sm bg-border overflow-hidden">
        <div
          className="h-full bg-primary transition-[width] duration-1000 ease-linear"
          style={{
            width: `${totalSeconds > 0 ? (secondsLeft / totalSeconds) * 100 : 0}%`,
          }}
        />
      </div>
    </>
  );
}

function ReauthFactor({
  fingerprint,
  approvalCode,
  onDone,
  onBack,
}: {
  fingerprint: string;
  approvalCode: string;
  onDone: (confirmationCode: string) => void;
  onBack: () => void;
}) {
  const mfaEnabled = useAuthStore((s) => s.mfaEnabled);
  const origin = useAuthStore((s) => s.origin);
  const isSso = origin === "saml";
  const needsMfa = profileManagedBy(origin) === "provider" && !mfaEnabled;
  const otp = useOtpInput(6);
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const formRef = useRef<HTMLFormElement>(null);

  useEffect(() => {
    formRef.current?.querySelector<HTMLInputElement>("input")?.focus();
  }, []);

  useEffect(() => {
    if (!isSso) return undefined;

    const onMessage = (event: MessageEvent) => {
      if (event.origin !== window.location.origin) return;
      const message = event.data as
        { type?: string; confirmationCode?: string } | undefined;
      if (message?.type === "sso-reauth-ok") {
        onDone(message.confirmationCode ?? "");
      } else if (message?.type === "sso-reauth-error") {
        setError(
          "Re-authentication with your provider failed. Please try again.",
        );
        setSubmitting(false);
      }
    };
    window.addEventListener("message", onMessage);

    return () => window.removeEventListener("message", onMessage);
  }, [isSso, onDone]);

  const canSubmit =
    isSso ||
    (mfaEnabled ? otp.isComplete : !needsMfa && password.length > 0);

  const startSso = () => {
    if (submitting) return;
    setSubmitting(true);
    setError(null);
    getSamlReauthUrl({
      query: { fingerprint, approval_code: approvalCode },
      throwOnError: true,
    })
      .then(({ data: { url } }) => {
        if (!window.open(url, "sso-reauth", "width=520,height=680")) {
          setError(
            "Pop-up blocked. Allow pop-ups for this site and try again.",
          );
          setSubmitting(false);
        }
      })
      .catch(() => {
        setError("Could not start SSO re-authentication.");
        setSubmitting(false);
      });
  };

  const submit = async () => {
    if (!canSubmit || submitting) return;
    setSubmitting(true);
    setError(null);
    try {
      const result = await webTerminalReauth({
        body: {
          ...(mfaEnabled ? { code: otp.getValue() } : { password }),
          fingerprint,
          approval_code: approvalCode,
        },
        throwOnError: true,
      });
      onDone(result.data?.confirmation_code ?? "");
    } catch (err) {
      const status = isSdkError(err) ? err.status : undefined;
      setError(
        lockoutMessage(err) ??
          (status === 403
            ? mfaEnabled
              ? "Invalid code. It changes every 30 seconds — enter the current one."
              : "Incorrect password."
            : "Re-authentication failed. Please try again."),
      );
      if (mfaEnabled) otp.reset();
      setSubmitting(false);
    }
  };

  return (
    <form
      ref={formRef}
      onSubmit={(e) => {
        e.preventDefault();
        if (isSso) startSso();
        else void submit();
      }}
      className="space-y-4"
    >
      {isSso ? (
        <p className="text-sm text-text-muted">
          A window opens for you to sign in again with your identity provider.
          The login continues once you finish.
        </p>
      ) : needsMfa ? (
        <p className="text-sm text-text-muted">
          Your account signs in through an identity provider and has no
          password, so ShellHub confirms it is you with a code from an
          authenticator app.{" "}
          <Link
            to="/account/security"
            className="text-primary underline underline-offset-2"
          >
            Enable MFA
          </Link>
          , then come back to this page.
        </p>
      ) : mfaEnabled ? (
        <OtpCells
          otp={otp}
          label="Verification Code"
          centered
          numeric
        />
      ) : (
        <InputField
          id="reauth-password"
          type="password"
          label="Account password"
          value={password}
          onChange={setPassword}
          placeholder="Enter your password"
        />
      )}

      {error && (
        <p className="text-sm text-accent-red animate-shake" role="alert">
          {error}
        </p>
      )}

      <div className="flex justify-end gap-2">
        <Button
          type="button"
          variant="ghost"
          size="md"
          disabled={submitting}
          icon={<ArrowLeftIcon className="w-4 h-4" strokeWidth={2} />}
          onClick={onBack}
        >
          Back
        </Button>
        <Button
          type="submit"
          variant="primary"
          size="md"
          loading={submitting}
          disabled={!canSubmit}
          icon={<CheckCircleIcon className="w-4 h-4" strokeWidth={2} />}
        >
          Re-authenticate
        </Button>
      </div>
    </form>
  );
}

function useNamespaceMismatch(namespace: string) {
  const currentTenant = useAuthStore((s) => s.tenant);
  const { namespaces } = useNamespaces();
  const switchNs = useSwitchNamespace();
  const { pathname } = useLocation();

  const target = namespaces.find((ns) => ns.name === namespace);
  const elsewhere =
    !!namespace && !!target && target.tenant_id !== currentTenant;

  return {
    elsewhere,
    currentName:
      namespaces.find((ns) => ns.tenant_id === currentTenant)?.name ?? "",
    switching: switchNs.isPending,
    switchToTarget: () => {
      if (target)
        void switchNs.mutateAsync({
          tenantId: target.tenant_id,
          redirectTo: pathname,
        });
    },
  };
}

function BindingCard({
  details,
  elsewhere,
  currentName,
}: {
  details: ApprovalDetails;
  elsewhere: boolean;
  currentName: string;
}) {
  const { name, email, user } = useAuthStore();
  const { code = "" } = useParams<{ code: string }>();
  const { signOut: switchAccount } = useSignOut(FLOWS.new.path(code));

  const displayName = name || user || email || "Your account";

  return (
    <div className="rounded-xl border border-border-light overflow-hidden mb-4">
      <div className="flex items-center gap-3 px-4 py-3 bg-card">
        <span className="grid place-items-center w-9 h-9 rounded-lg bg-hover-medium border border-border-light shrink-0">
          <KeyIcon className="w-4 h-4 text-text-secondary" strokeWidth={1.5} />
        </span>
        <div className="min-w-0">
          <p className="font-mono text-2xs uppercase tracking-label text-text-muted">
            the key, from {details.ipAddress || "an unknown address"}
          </p>
          <p className="font-mono text-xs text-text-secondary truncate">
            {details.fingerprint || "—"}
          </p>
        </div>
      </div>

      <div className="relative h-px bg-border">
        <span className="absolute left-5 top-1/2 -translate-y-1/2 grid place-items-center w-6 h-6 rounded-full bg-card border border-border-light">
          <ArrowDownIcon className="w-3 h-3 text-primary" strokeWidth={2} />
        </span>
      </div>

      <div className="flex items-center gap-3.5 px-4 py-4 bg-gradient-to-br from-primary-200 to-primary-50 border-t border-primary/25">
        <span className="grid place-items-center w-12 h-12 rounded-xl bg-primary/20 border border-primary/40 text-white font-mono font-semibold shrink-0">
          {getInitials(displayName) || "?"}
        </span>
        <div className="min-w-0">
          <p className="font-mono text-2xs uppercase tracking-label text-primary mb-0.5">
            added to
          </p>
          <p className="text-base font-semibold text-text-primary truncate">
            {displayName}
          </p>
          {email && (
            <p className="font-mono text-xs text-text-secondary truncate">
              {email}
            </p>
          )}
        </div>
      </div>

      {details.namespace && (
        <div
          className={`flex items-center gap-3.5 px-4 py-3 border-t ${elsewhere ? "border-accent-yellow/30 bg-accent-yellow/[0.07]" : "border-border bg-black/20"}`}
        >
          <span
            className={`grid place-items-center w-9 h-9 rounded-lg border font-mono text-2xs font-bold shrink-0 ${elsewhere ? "bg-accent-yellow/15 border-accent-yellow/30 text-accent-yellow" : "bg-primary/15 border-primary/20 text-primary"}`}
          >
            {getInitials(details.namespace)}
          </span>
          <div className="min-w-0">
            <p
              className={`font-mono text-2xs uppercase tracking-label ${elsewhere ? "text-accent-yellow" : "text-text-muted"}`}
            >
              {elsewhere ? "not your active namespace" : "in the namespace"}
            </p>
            <p className="text-sm font-semibold text-text-primary truncate">
              {details.namespace}
            </p>
            {elsewhere && currentName && (
              <p className="text-2xs text-text-secondary truncate mt-0.5">
                Active namespace: {currentName}
              </p>
            )}
          </div>
        </div>
      )}

      <div className="flex justify-end px-4 py-2 border-t border-border bg-black/20">
        <button
          type="button"
          onClick={switchAccount}
          className="text-xs text-primary underline underline-offset-2 hover:text-primary-600"
        >
          Not you? Sign in as someone else
        </button>
      </div>
    </div>
  );
}

function reauthWindowSentence(periodSeconds: number) {
  if (periodSeconds <= 0) return "";

  const hours = Math.round(periodSeconds / 3600);
  const window =
    hours >= 1
      ? `${hours} ${hours === 1 ? "hour" : "hours"}`
      : `${Math.max(1, Math.round(periodSeconds / 60))} minutes`;

  return ` Connecting with it again won't ask for the next ${window}.`;
}

function CodeBlock({ label, code }: { label: string; code: string }) {
  return (
    <div className="mb-6">
      <div className="font-mono text-2xs uppercase tracking-wider text-text-muted mb-2">
        {label}
      </div>
      <output
        aria-label={label}
        className="block font-mono text-2xl tracking-[0.3em] text-primary select-all"
      >
        {groupCode(code)}
      </output>
      <CopyButton text={code} showLabel className="mt-3" />
    </div>
  );
}

function groupCode(code: string) {
  if (code.length !== 8) return code;

  return `${code.slice(0, 4)} ${code.slice(4)}`;
}

function SpecRow({
  label,
  value,
  mono,
}: {
  label: string;
  value?: string;
  mono?: boolean;
}) {
  return (
    <div className="flex items-center justify-between gap-4 py-1.5 border-t border-border/70 first:border-t-0">
      <dt className="font-mono text-2xs uppercase tracking-wider text-text-muted">
        {label}
      </dt>
      <dd
        className={`font-mono text-xs truncate ${mono ? "text-primary tracking-widest" : "text-text-primary"}`}
      >
        {value || "—"}
      </dd>
    </div>
  );
}

const TONES = {
  error: {
    ring: "bg-accent-red/10 border-accent-red/20",
    icon: "text-accent-red",
  },
  success: {
    ring: "bg-accent-green/10 border-accent-green/20",
    icon: "text-accent-green",
  },
} as const;

function ResultMessage({
  tone,
  icon,
  title,
  description,
  action,
  children,
}: {
  tone: keyof typeof TONES;
  icon: React.ReactNode;
  title: string;
  description: React.ReactNode;
  action?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <div className="text-center animate-slide-up">
      <div
        className={`inline-flex items-center justify-center w-14 h-14 rounded-2xl border mb-5 ${TONES[tone].ring}`}
      >
        <span className={TONES[tone].icon}>{icon}</span>
      </div>
      <h2 className="text-lg font-semibold text-text-primary mb-2">{title}</h2>
      <p className="text-sm text-text-secondary leading-relaxed mb-6">
        {description}
      </p>
      {children}
      {action}
    </div>
  );
}
