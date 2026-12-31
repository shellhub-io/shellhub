import { useId, useState, type SubmitEvent } from "react";
import { apiErrorMessage, isSdkError } from "@/api/errors";
import CheckboxField from "@/components/common/fields/CheckboxField";
import AskDialog from "@/components/friendly/AskDialog";
import Choices from "@/components/friendly/Choices";
import { useCreateAccessPolicy } from "@/hooks/useAccessPolicyRequests";
import { useCreateApiKey } from "@/hooks/useApiKeyRequests";
import { useHasPermission } from "@/hooks/useHasPermission";
import { useCommandsAvailable } from "@/hooks/useNamespaceLegacy";
import { useTags } from "@/hooks/useTagRequests";
import { MAX_POLICY_TAGS } from "@/pages/access-policies/usePolicyForm";
import { MCP_CLIENTS } from "@/pages/mcp/mcpClients";
import {
  buildRegisterMcpKeyBody,
  buildRegisterMcpPolicyBody,
  REGISTER_MCP_DEFAULTS,
  registerMcpSchema,
  type RegisterMcpFormValues,
} from "@/pages/mcp/registerMcpSchema";
import { useMcpConnections } from "@/pages/mcp/useMcpConnections";
import { EXPIRY_OPTIONS } from "@/pages/team/helpers";
import { KEY_NAME_MAX_LENGTH } from "@/utils/validation";
import AgentPicker from "./AgentPicker";
import ConnectAgent from "./ConnectAgent";

const REFUSALS: Partial<Record<number, string>> = {
  400: "This name cannot be used. Try another one.",
  403: "Your role cannot add an agent that does this. Ask an administrator or the owner.",
  409: "There is already an agent or an API key with this name.",
};

function freeName(base: string, taken: string[]): string {
  let name = base;
  for (let next = 2; taken.includes(name); next++) name = `${base}-${next}`;
  return name;
}

function WhereItRuns({
  values,
  onChange,
}: {
  values: RegisterMcpFormValues;
  onChange: (change: Partial<RegisterMcpFormValues>) => void;
}) {
  const id = useId();
  const { tags } = useTags();
  const picked = values.tags;

  return (
    <div className="ml-7 mt-3 rounded-xl bg-card p-4">
      <p className="mb-2 font-medium text-text-primary">On which devices?</p>
      <Choices
        choices={[
          { value: "all", label: "Every device" },
          { value: "tags", label: "The ones with a tag" },
        ]}
        isPicked={(value) => values.reach === value}
        onPick={(value) =>
          onChange({ reach: value === "all" ? "all" : "tags" })
        }
      />
      {values.reach === "tags" && (
        <div className="mt-3">
          {tags.length > 0 ? (
            <Choices
              choices={tags.map(({ name }) => ({
                value: name,
                label: name,
                disabled:
                  picked.length >= MAX_POLICY_TAGS && !picked.includes(name),
              }))}
              isPicked={(name) => picked.includes(name)}
              onPick={(name) =>
                onChange({
                  tags: picked.includes(name)
                    ? picked.filter((other) => other !== name)
                    : [...picked, name],
                })
              }
            />
          ) : (
            <p>There are no tags in this namespace. Tag a device first.</p>
          )}
        </div>
      )}
      <label
        htmlFor={id}
        className="mb-1.5 mt-4 block font-medium text-text-primary"
      >
        As which users?
      </label>
      <input
        id={id}
        value={values.logins}
        onChange={(event) => onChange({ logins: event.target.value })}
        placeholder="deploy, readonly"
        autoComplete="off"
        autoCapitalize="off"
        spellCheck={false}
        className="friendly-input w-full"
      />
      <p className="mt-1.5 text-sm text-text-muted">
        The logins on the device, separated by commas.
      </p>
    </div>
  );
}

/**
 * Adds an AI agent to the namespace, in the friendly interface: which one it is and what it may do,
 * and then how to connect it, the only time its key is shown. One that runs commands also gets the
 * access policy that lets it; when that policy cannot be written the agent stays, and the dialog
 * says what is missing. Running commands is offered only where they work and to whoever may write
 * policies. client is the key in MCP_CLIENTS it opens on.
 */
export default function AddAgentDialog({
  client: initialClient = MCP_CLIENTS[0].key,
  onClose,
}: {
  client?: string;
  onClose: () => void;
}) {
  const id = useId();
  const { connections } = useMcpConnections();
  const taken = connections.map(({ name }) => name);
  const createKey = useCreateApiKey();
  const createPolicy = useCreateAccessPolicy();
  const commandsAvailable = useCommandsAvailable();
  const writesPolicies = useHasPermission("AccessPolicyManage");
  const offersCommands = commandsAvailable && writesPolicies;

  const [clientKey, setClientKey] = useState<string | null>(initialClient);
  const [ownName, setOwnName] = useState<string | null>(null);
  const [form, setForm] = useState(REGISTER_MCP_DEFAULTS);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<string | null>(null);
  const [added, setAdded] = useState<{ name: string; key: string } | null>(
    null,
  );
  const [policyFailed, setPolicyFailed] = useState(false);

  const client = MCP_CLIENTS.find(({ key }) => key === clientKey);
  const values = {
    ...form,
    name: ownName ?? freeName(clientKey ?? "ai-agent", taken),
    run: offersCommands && form.run,
  };
  const valid = registerMcpSchema.safeParse(values).success;
  const change = (part: Partial<RegisterMcpFormValues>) =>
    setForm((current) => ({ ...current, ...part }));

  const add = async (event: SubmitEvent) => {
    event.preventDefault();
    if (!valid || busy) return;
    setBusy(true);
    setRefusal(null);
    try {
      const created = await createKey.mutateAsync({
        body: buildRegisterMcpKeyBody(values),
      });
      const policy = buildRegisterMcpPolicyBody(values, created.id);
      if (policy)
        await createPolicy
          .mutateAsync({ body: policy })
          .catch(() => setPolicyFailed(true));
      setAdded({ name: values.name, key: created.key });
    } catch (error) {
      setRefusal(
        (isSdkError(error) && REFUSALS[error.status]) || apiErrorMessage(error),
      );
    } finally {
      setBusy(false);
    }
  };

  if (added)
    return (
      <AskDialog
        wide
        title={`Connect ${client?.label ?? "your agent"}`}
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
        <p className="mb-4">
          {added.name} is added. Copy this now, since its key is not shown
          again.
        </p>
        {policyFailed && (
          <p role="alert" className="mb-4 text-sm text-accent-red">
            It cannot run commands yet: its access policy could not be created.
            Add one in Access Policies.
          </p>
        )}
        <ConnectAgent client={client} apiKey={added.key} />
        {values.run && !policyFailed && (
          <p className="mt-4 text-sm">
            The first time it runs a command, it gives you a link to allow it.
          </p>
        )}
      </AskDialog>
    );

  return (
    <AskDialog
      wide
      title="Add an AI agent"
      onClose={onClose}
      form={(event) => void add(event)}
      actions={
        <>
          <button
            type="button"
            className="friendly-button"
            disabled={busy}
            onClick={onClose}
          >
            Not now
          </button>
          <button
            type="submit"
            className="friendly-button"
            data-tone="go"
            disabled={!valid || busy}
          >
            Add agent
          </button>
        </>
      }
    >
      <p className="mb-2 mt-4 font-medium text-text-primary">Which one?</p>
      <AgentPicker value={clientKey} onChange={setClientKey} />

      <label
        htmlFor={`${id}-name`}
        className="mb-1.5 mt-5 block font-medium text-text-primary"
      >
        Name
      </label>
      <input
        id={`${id}-name`}
        value={values.name}
        onChange={(event) => setOwnName(event.target.value)}
        maxLength={KEY_NAME_MAX_LENGTH}
        aria-describedby={`${id}-name-hint`}
        autoComplete="off"
        spellCheck={false}
        className="friendly-input w-full"
      />
      <p id={`${id}-name-hint`} className="mt-1.5 text-sm text-text-muted">
        3 to 20 letters, numbers, - or _.
      </p>

      <p className="mb-2.5 mt-5 font-medium text-text-primary">
        What can it do?
      </p>
      <div className="grid gap-3">
        <CheckboxField
          id={`${id}-see`}
          label="See devices and sessions"
          checked
          disabled
          onChange={() => undefined}
        />
        {offersCommands && (
          <div>
            <CheckboxField
              id={`${id}-run`}
              label="Run commands"
              description="Only where you say below."
              checked={form.run}
              onChange={(run) => change({ run })}
            />
            {form.run && <WhereItRuns values={form} onChange={change} />}
          </div>
        )}
        <CheckboxField
          id={`${id}-manage`}
          label="Manage devices"
          description="Accept, reject, rename and remove them."
          checked={form.manage}
          onChange={(manage) => change({ manage })}
        />
      </div>

      <p className="mb-2 mt-5 font-medium text-text-primary">Expires in</p>
      <Choices
        choices={EXPIRY_OPTIONS.map(({ label, value }) => ({
          value: String(value),
          label,
        }))}
        isPicked={(value) => value === form.expiresIn}
        onPick={(expiresIn) => change({ expiresIn })}
      />
      {refusal && (
        <p role="alert" className="mt-3 text-sm text-accent-red">
          {refusal}
        </p>
      )}
    </AskDialog>
  );
}
