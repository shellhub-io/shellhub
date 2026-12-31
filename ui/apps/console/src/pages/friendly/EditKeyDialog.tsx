import { useState, type SubmitEvent } from "react";
import { apiErrorMessage, isSdkError } from "@/api/errors";
import type { ApiKey } from "@/client";
import AskDialog from "@/components/friendly/AskDialog";
import { useUpdateApiKey } from "@/hooks/useApiKeyRequests";
import { assignableRoleOr } from "@/pages/team/helpers";
import { validateKeyName } from "@/utils/validation";
import KeyFields from "./KeyFields";

/**
 * Changes an API key's name and role, in the friendly interface. The key itself stays the same and
 * is not shown. An MCP connection keeps its name, which its AI client uses to find its SSH key.
 */
export default function EditKeyDialog({
  apiKey,
  onClose,
}: {
  apiKey: ApiKey;
  onClose: () => void;
}) {
  const update = useUpdateApiKey();
  const fixedName = apiKey.type === "mcp";
  const [name, setName] = useState(apiKey.name);
  const [role, setRole] = useState(
    assignableRoleOr(apiKey.role, "administrator"),
  );
  const [refusal, setRefusal] = useState<string | null>(null);
  const unchanged = name === apiKey.name && role === apiKey.role;
  const valid = name === apiKey.name || validateKeyName(name) === null;
  const blocked = unchanged || !valid || update.isPending;

  const save = async (event: SubmitEvent) => {
    event.preventDefault();
    if (blocked) return;
    setRefusal(null);
    try {
      await update.mutateAsync({
        path: { key: apiKey.name },
        body: { name, role },
      });
      onClose();
    } catch (error) {
      setRefusal(
        isSdkError(error) && error.status === 409
          ? "There is already a key with this name."
          : apiErrorMessage(error),
      );
    }
  };

  return (
    <AskDialog
      title={`Edit ${apiKey.name}`}
      onClose={onClose}
      form={(event) => void save(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={update.isPending}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={blocked}
          >
            Save
          </button>
        </>
      }
    >
      <p>The key itself stays the same, so whatever uses it keeps working.</p>
      <KeyFields
        name={name}
        onNameChange={setName}
        fixedName={fixedName}
        role={role}
        onRoleChange={setRole}
      />
      {refusal && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {refusal}
        </p>
      )}
    </AskDialog>
  );
}
