import { PlusIcon, TrashIcon } from "@heroicons/react/24/outline";
import { useId, useState, type ReactNode, type SubmitEvent } from "react";
import { Link } from "react-router-dom";
import { apiErrorMessage } from "@/api/errors";
import type { AccessPolicy, ApiKey, SshIdentity } from "@/client";
import CheckboxField from "@/components/common/fields/CheckboxField";
import KeyFileInput from "@/components/common/fields/KeyFileInput";
import AskDialog from "@/components/friendly/AskDialog";
import Choices from "@/components/friendly/Choices";
import ConfirmAction from "@/components/friendly/ConfirmAction";
import {
  identityEnding,
  identityFailure,
} from "@/components/friendly/identityWords";
import {
  policyConditions,
  policyWords,
} from "@/components/friendly/policyWords";
import RowActions from "@/components/friendly/RowActions";
import { useAccessPolicies } from "@/hooks/useAccessPolicyRequests";
import { useCommandsAvailable } from "@/hooks/useNamespaceLegacy";
import { useRowAction } from "@/hooks/useRowAction";
import {
  useAddApiKeySshIdentity,
  useApiKeySshIdentities,
  useDeleteSSHIdentity,
} from "@/hooks/useSSHIdentityRequests";
import { EXPIRY_OPTIONS } from "@/pages/team/helpers";
import { formatDateShort } from "@/utils/date";
import {
  identityLifecyclePayload,
  isAlreadyEnrolled,
  isIdentityLimitReached,
  SSH_IDENTITY_LIMIT_MESSAGE,
  sshIdentityEndOfLife,
} from "@/utils/sshIdentity";
import { isPublicKeyValid } from "@/utils/sshKeys";
import { capitalize } from "@/utils/string";
import { NAME_MAX_LENGTH } from "@/utils/validation";

const NAMES = { memberEmail: () => undefined, apiKeyName: () => undefined };

function AddSshKey({
  keyName,
  onClose,
}: {
  keyName: string;
  onClose: () => void;
}) {
  const id = useId();
  const add = useAddApiKeySshIdentity();
  const [name, setName] = useState("");
  const [data, setData] = useState("");
  const [expiry, setExpiry] = useState("-1");
  const [once, setOnce] = useState(false);
  const [taken, setTaken] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const malformed = data.trim() !== "" && !isPublicKeyValid(data);
  const ready = name.trim() !== "" && data.trim() !== "" && !malformed;

  const send = async (event: SubmitEvent) => {
    event.preventDefault();
    if (!ready || add.isPending) return;
    setRefusal(null);
    setTaken(false);
    try {
      await add.mutateAsync({
        path: { name: keyName },
        body: {
          name: name.trim(),
          data: data.trim(),
          ...identityLifecyclePayload(expiry, once),
        },
      });
      onClose();
    } catch (error) {
      if (isAlreadyEnrolled(error)) setTaken(true);
      else
        setRefusal(
          isIdentityLimitReached(error)
            ? SSH_IDENTITY_LIMIT_MESSAGE
            : apiErrorMessage(error),
        );
    }
  };

  return (
    <AskDialog
      wide
      title={`Add an SSH key to ${keyName}`}
      onClose={onClose}
      form={(event) => void send(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={add.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={!ready || add.isPending}
          >
            Add SSH key
          </button>
        </>
      }
    >
      <p className="mb-5">
        Only the public half comes here. The private one stays where your script
        or tool runs.
      </p>
      <KeyFileInput
        id={`${id}-data`}
        label="Public key"
        value={data}
        onChange={(value) => {
          setData(value);
          setTaken(false);
        }}
        validate={isPublicKeyValid}
        onFileName={(file) => {
          if (!name) setName(file.slice(0, NAME_MAX_LENGTH));
        }}
        error={
          malformed
            ? "This is not a public key."
            : taken
              ? "This key is already in use in this namespace."
              : undefined
        }
        accept=".pub,.pem,.key,.txt"
        placeholder="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5..."
        rows={3}
      />
      <label
        htmlFor={`${id}-name`}
        className="mt-5 block font-medium text-text-primary"
      >
        Name
      </label>
      <input
        id={`${id}-name`}
        value={name}
        onChange={(event) => setName(event.target.value)}
        maxLength={NAME_MAX_LENGTH}
        placeholder="deploy server"
        autoComplete="off"
        spellCheck={false}
        className="friendly-input mt-1.5 w-full"
      />
      <p className="mb-2 mt-5 font-medium text-text-primary">Expires in</p>
      <Choices
        choices={EXPIRY_OPTIONS.map(({ label, value }) => ({
          value: String(value),
          label,
        }))}
        isPicked={(value) => value === expiry}
        onPick={setExpiry}
      />
      <div className="mt-5">
        <CheckboxField
          id={`${id}-once`}
          label="Works only once"
          description="It stops working after the first connection."
          checked={once}
          onChange={setOnce}
        />
      </div>
      {refusal && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {refusal}
        </p>
      )}
    </AskDialog>
  );
}

function Half({
  title,
  action,
  children,
}: {
  title: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <section className="mt-6">
      <div className="mb-1.5 flex min-h-10 items-center justify-between gap-3">
        <h3 className="text-lg font-semibold text-text-primary">{title}</h3>
        {action}
      </div>
      {children}
    </section>
  );
}

function SshKey({
  identity,
  onRemove,
}: {
  identity: SshIdentity;
  onRemove: () => void;
}) {
  const end = sshIdentityEndOfLife(identity);
  const failure = identityFailure(end);

  return (
    <li className="flex items-center gap-3 py-3">
      <div className="min-w-0 flex-1">
        <p className="break-words font-medium text-text-primary">
          {identity.name}
        </p>
        <p className={failure ? "text-sm text-accent-red" : "text-sm"}>
          {failure ??
            [
              identity.last_used_at
                ? `Last used ${formatDateShort(identity.last_used_at)}`
                : "Never used",
              identityEnding(end),
            ]
              .filter(Boolean)
              .join(" · ")}
        </p>
      </div>
      <div className="friendly-actions">
        <RowActions
          actions={[
            {
              label: "Remove",
              name: identity.name,
              icon: <TrashIcon />,
              onSelect: onRemove,
              danger: true,
            },
          ]}
        />
      </div>
    </li>
  );
}

function Reach({ policy }: { policy: AccessPolicy }) {
  const { can, where, as } = policyWords(policy, NAMES);

  return (
    <li className="py-3">
      <p className="text-text-primary">
        {capitalize(can)} <b className="font-semibold">{where}</b> as{" "}
        <b className="font-semibold">{as}</b>
      </p>
      {policyConditions(policy).map((condition) => (
        <p key={condition} className="text-sm">
          {condition}
        </p>
      ))}
      <Link
        to={`/access-policies/${policy.id}`}
        className="friendly-link text-sm"
      >
        {policy.name}
      </Link>
    </li>
  );
}

/**
 * What lets an API key reach devices: the SSH keys it signs in with and the access policies that
 * name it, since either alone reaches nothing. An AI agent's SSH keys can be removed here but not
 * added, because the agent asks for its own. Adding and removing take the dialog's place until they
 * are done.
 */
export default function KeyAccessDialog({
  apiKey,
  onClose,
}: {
  apiKey: ApiKey;
  onClose: () => void;
}) {
  const isAgent = apiKey.type === "mcp";
  const { identities, isLoading, error } = useApiKeySshIdentities(apiKey.name);
  const {
    policies,
    isLoading: policiesLoading,
    error: policiesError,
  } = useAccessPolicies();
  const hasPolicies = useCommandsAvailable();
  const deletion = useDeleteSSHIdentity();
  const removal = useRowAction({
    item: "SSH key",
    verb: "remove",
    run: ({ id }: SshIdentity) => deletion.mutateAsync({ path: { id } }),
  });
  const [adding, setAdding] = useState(false);
  const reaching = policies.filter(
    ({ subject }) => subject.type === "api-key" && subject.value === apiKey.id,
  );

  if (adding)
    return <AddSshKey keyName={apiKey.name} onClose={() => setAdding(false)} />;

  if (removal.target)
    return (
      <ConfirmAction
        title={`Remove ${removal.target.name}?`}
        label="Remove"
        tone="bad"
        action={removal}
      >
        {isAgent
          ? `${apiKey.name} asks for a new SSH key the next time it runs a command.`
          : "Whatever connects with this SSH key stops being able to."}
      </ConfirmAction>
    );

  return (
    <AskDialog
      wide
      title={`Device access of ${apiKey.name}`}
      onClose={onClose}
      actions={
        <button
          type="button"
          className="friendly-button"
          data-tone="go"
          data-autofocus
          onClick={onClose}
        >
          Done
        </button>
      }
    >
      <p>
        It takes two things: an SSH key to sign in with, and a policy that says
        where.
      </p>

      <Half
        title="SSH keys"
        action={
          !isAgent && (
            <button
              type="button"
              className="friendly-button"
              onClick={() => setAdding(true)}
            >
              <PlusIcon className="h-5 w-5" strokeWidth={2} />
              Add SSH key
            </button>
          )
        }
      >
        {error ? (
          <p role="alert" className="text-accent-red">
            Could not load the SSH keys.
          </p>
        ) : isLoading ? null : identities.length === 0 ? (
          <p>
            {isAgent
              ? "None yet. The first time it runs a command, it gives you a link to allow its own."
              : "None yet, so it cannot sign in to any device."}
          </p>
        ) : (
          <ul className="friendly-rows border-t border-border">
            {identities.map((identity) => (
              <SshKey
                key={identity.id}
                identity={identity}
                onRemove={() => removal.open(identity)}
              />
            ))}
          </ul>
        )}
      </Half>

      <Half
        title="Where it can go"
        action={
          hasPolicies && (
            <Link to="/access-policies/new" className="friendly-link">
              Add a policy
            </Link>
          )
        }
      >
        {policiesError ? (
          <p role="alert" className="text-accent-red">
            Could not load the access policies.
          </p>
        ) : policiesLoading ? null : reaching.length === 0 ? (
          <p>Nowhere yet. No access policy names it.</p>
        ) : (
          <ul className="friendly-rows border-t border-border">
            {reaching.map((policy) => (
              <Reach key={policy.id} policy={policy} />
            ))}
          </ul>
        )}
      </Half>
    </AskDialog>
  );
}
