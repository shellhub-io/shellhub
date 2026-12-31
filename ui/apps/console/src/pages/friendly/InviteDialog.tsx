import { useId, useState, type SubmitEvent } from "react";
import { isSdkError } from "@/api/errors";
import CopyButton from "@/components/common/CopyButton";
import AskDialog from "@/components/friendly/AskDialog";
import RolePicker from "@/components/friendly/RolePicker";
import { features } from "@/edition";
import { useGenerateInvitationLink } from "@/hooks/useInvitationRequests";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { type AssignableRole } from "@/pages/team/helpers";
import { EMAIL_REGEX } from "@/utils/validation";

const REFUSALS: Partial<Record<number, string>> = {
  400: "That does not look like an email address.",
  403: "You may not invite people here.",
  404: "No account has this email yet, so there is nobody to invite.",
  409: "This person is already here, or was already invited.",
};

type Outcome = { link: string } | { added: true };

/**
 * Invites someone to the namespace by email, with the role they get, in the friendly interface. It
 * ends by saying what happened: the person was added right away, since they already had an account,
 * or their link is ready, and emailed where the edition sends mail.
 */
export default function InviteDialog({
  tenantId,
  onClose,
}: {
  tenantId: string;
  onClose: () => void;
}) {
  const id = useId();
  const { namespace } = useCurrentNamespace();
  const invite = useGenerateInvitationLink();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<AssignableRole>("operator");
  const [refusal, setRefusal] = useState<string | null>(null);
  const [outcome, setOutcome] = useState<Outcome | null>(null);
  const address = email.trim();
  const valid = EMAIL_REGEX.test(address);

  const send = async (event: SubmitEvent) => {
    event.preventDefault();
    if (!valid || invite.isPending) return;
    setRefusal(null);
    try {
      const { link } = await invite.mutateAsync({
        path: { tenant: tenantId },
        body: { email: address, role },
      });
      setOutcome(link ? { link } : { added: true });
    } catch (error) {
      setRefusal(
        (isSdkError(error) && REFUSALS[error.status]) ||
          "Could not send the invitation. Try again.",
      );
    }
  };

  if (outcome)
    return (
      <AskDialog
        title={
          "added" in outcome ? `${address} is in` : `${address} is invited`
        }
        onClose={onClose}
        actions={
          <button
            type="button"
            className="friendly-button"
            data-tone="go"
            onClick={onClose}
          >
            Done
          </button>
        }
      >
        {"added" in outcome ? (
          <p>
            They already had an account, so they are a member now, as {role}.
          </p>
        ) : (
          <>
            <p>
              {features().selfService
                ? "We emailed them the link. You can also send it yourself; it works for this address only and for 7 days."
                : "Send them this link. It works for this address only and for 7 days."}
            </p>
            <p className="mt-3 flex items-center gap-2 rounded-xl bg-card px-3 py-2">
              <code className="min-w-0 flex-1 truncate text-sm text-text-primary">
                {outcome.link}
              </code>
              <CopyButton text={outcome.link} />
            </p>
          </>
        )}
      </AskDialog>
    );

  return (
    <AskDialog
      title={`Invite people to ${namespace?.name ?? "this namespace"}`}
      onClose={onClose}
      form={(event) => void send(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={invite.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={!valid || invite.isPending}
          >
            Invite
          </button>
        </>
      }
    >
      <p>They get their own login, so nobody shares a password.</p>
      <label htmlFor={id} className="mt-5 block font-medium text-text-primary">
        Email
      </label>
      <input
        id={id}
        data-autofocus
        type="email"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        placeholder="name@example.com"
        autoComplete="off"
        spellCheck={false}
        className="friendly-input mt-1.5 w-full"
      />
      <p className="mb-2 mt-5 font-medium text-text-primary">As</p>
      <RolePicker value={role} onChange={setRole} />
      {refusal && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {refusal}
        </p>
      )}
    </AskDialog>
  );
}
