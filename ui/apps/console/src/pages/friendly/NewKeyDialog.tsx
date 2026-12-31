import { useState, type SubmitEvent } from "react";
import { apiErrorMessage, isSdkError } from "@/api/errors";
import CopyButton from "@/components/common/CopyButton";
import AskDialog from "@/components/friendly/AskDialog";
import Choices from "@/components/friendly/Choices";
import { useCreateApiKey } from "@/hooks/useApiKeyRequests";
import { EXPIRY_OPTIONS, type AssignableRole } from "@/pages/team/helpers";
import { validateKeyName } from "@/utils/validation";
import KeyFields from "./KeyFields";

type Expiry = (typeof EXPIRY_OPTIONS)[number]["value"];

/**
 * Creates an API key and then shows it, in the friendly interface. That is the only time the key
 * can be read, and closing the dialog forgets it. A refused name keeps the form as it was filled.
 */
export default function NewKeyDialog({ onClose }: { onClose: () => void }) {
  const create = useCreateApiKey();
  const [name, setName] = useState("");
  const [role, setRole] = useState<AssignableRole>("operator");
  const [expiry, setExpiry] = useState<Expiry>(30);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [secret, setSecret] = useState<string | null>(null);
  const valid = validateKeyName(name) === null;

  const send = async (event: SubmitEvent) => {
    event.preventDefault();
    if (!valid || create.isPending) return;
    setRefusal(null);
    try {
      const { key } = await create.mutateAsync({
        body: { name, role, expires_at: expiry },
      });
      setSecret(key);
    } catch (error) {
      setRefusal(
        isSdkError(error) && error.status === 409
          ? "There is already a key with this name."
          : apiErrorMessage(error),
      );
    }
  };

  if (secret)
    return (
      <AskDialog
        title={`${name} is ready`}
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
        <p>Copy the key now. You will not be able to see it again.</p>
        <p className="mt-3 flex items-center gap-2 rounded-xl bg-card px-3 py-2">
          <code className="min-w-0 flex-1 break-all text-sm text-text-primary">
            {secret}
          </code>
          <CopyButton text={secret} />
        </p>
      </AskDialog>
    );

  return (
    <AskDialog
      title="New API key"
      onClose={onClose}
      form={(event) => void send(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={create.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={!valid || create.isPending}
          >
            Create key
          </button>
        </>
      }
    >
      <p>For a script or a tool, so it does not use anyone&apos;s password.</p>
      <KeyFields
        name={name}
        onNameChange={setName}
        role={role}
        onRoleChange={setRole}
      />
      <p className="mb-2 mt-5 font-medium text-text-primary">Expires in</p>
      <div className="[&_.friendly-chip]:!px-3">
        <Choices<Expiry>
          choices={[...EXPIRY_OPTIONS]}
          isPicked={(value) => value === expiry}
          onPick={setExpiry}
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
