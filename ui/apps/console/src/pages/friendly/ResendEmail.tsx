import { useResendEmail } from "@/hooks/useResendEmail";

/**
 * Sends an unconfirmed account its confirmation email again, counting down on the button until it
 * can be asked for once more. The server answers alike for an account that is already confirmed, so
 * "Sent" means the request was taken. Render it only where the edition sends email.
 */
export default function ResendEmail({
  email,
  name,
}: {
  email: string;
  name: string;
}) {
  const {
    handleResend,
    resendLoading,
    resendError,
    resendSuccess,
    resendCooldown,
  } = useResendEmail(email);
  const waiting = resendCooldown > 0;
  const idle = resendSuccess && waiting ? "Sent" : "Resend email";
  const label = resendLoading ? "Sending…" : idle;

  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 lg:justify-end">
      {resendError && (
        <p role="alert" className="text-sm text-accent-red">
          {resendError}
        </p>
      )}
      <button
        type="button"
        className="friendly-button tabular-nums"
        aria-label={`${label} to ${name}`}
        disabled={resendLoading || waiting}
        onClick={() => void handleResend()}
      >
        {label}
        {waiting && ` (${resendCooldown}s)`}
      </button>
    </div>
  );
}
