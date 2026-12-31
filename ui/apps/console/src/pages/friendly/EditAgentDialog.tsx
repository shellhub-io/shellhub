import { useId, useState, type SubmitEvent } from "react";
import { Link } from "react-router-dom";
import { apiErrorMessage } from "@/api/errors";
import type { ApiKey } from "@/client";
import CheckboxField from "@/components/common/fields/CheckboxField";
import AskDialog from "@/components/friendly/AskDialog";
import { useUpdateApiKey } from "@/hooks/useApiKeyRequests";
import { connectionRole } from "@/pages/mcp/connectionAbilities";

/**
 * Changes whether an AI agent manages devices. Where it runs commands is up to the access policies,
 * so the dialog points there. The name stays: the agent keeps its SSH key in a file named after it.
 */
export default function EditAgentDialog({
  agent,
  onClose,
}: {
  agent: ApiKey;
  onClose: () => void;
}) {
  const id = useId();
  const update = useUpdateApiKey();
  const manages = agent.role === "administrator";
  const [manage, setManage] = useState(manages);
  const [refusal, setRefusal] = useState<string | null>(null);
  const blocked = manage === manages || update.isPending;

  const save = async (event: SubmitEvent) => {
    event.preventDefault();
    if (blocked) return;
    setRefusal(null);
    try {
      await update.mutateAsync({
        path: { key: agent.name },
        body: { role: connectionRole(manage) },
      });
      onClose();
    } catch (error) {
      setRefusal(apiErrorMessage(error));
    }
  };

  return (
    <AskDialog
      title={`What can ${agent.name} do?`}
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
      <div className="mt-4 grid gap-3">
        <CheckboxField
          id={`${id}-see`}
          label="See devices and sessions"
          checked
          disabled
          onChange={() => undefined}
        />
        <CheckboxField
          id={`${id}-manage`}
          label="Manage devices"
          description="Accept, reject, rename and remove them."
          checked={manage}
          onChange={setManage}
        />
      </div>
      <p className="mt-4 text-sm">
        Where it runs commands is set in{" "}
        <Link to="/access-policies" className="friendly-link">
          Access Policies
        </Link>
        .
      </p>
      {refusal && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {refusal}
        </p>
      )}
    </AskDialog>
  );
}
