import { useState } from "react";
import { useWatch } from "react-hook-form";
import { useMutation } from "@tanstack/react-query";
import { SparklesIcon, CheckIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import { isSdkError } from "@/api/errors";
import {
  apiKeyCreateMutation,
  createAccessPolicyMutation,
  createApiKeySshIdentityMutation,
} from "@/client";
import Modal from "@/components/common/Modal";
import CheckboxField from "@/components/common/fields/CheckboxField";
import RadioPill from "@/components/common/fields/RadioPill";
import FormRootError from "@/components/common/fields/FormRootError";
import {
  FormCheckboxField,
  FormInputField,
  FormRadioGroupField,
  FormTagsSelector,
  FormTextareaField,
} from "@/components/common/fields/rhf";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useNamespaceLegacy } from "@/hooks/useNamespaceLegacy";
import { KEY_NAME_HINT, KEY_NAME_MAX_LENGTH } from "@/utils/validation";
import { EXPIRY_OPTIONS } from "../team/helpers";
import McpConfigPanel from "./McpConfigPanel";
import {
  registerMcpSchema,
  REGISTER_MCP_DEFAULTS,
  buildRegisterMcpKeyBody,
  buildRegisterMcpIdentityBody,
  buildRegisterMcpPolicyBody,
  type RegisterMcpFormValues,
} from "./registerMcpSchema";

/**
 * Registers a connection in one gesture: mints an MCP-typed API key with the role its
 * abilities need, enrolls the pasted public key as the key's SSH identity, writes the access
 * policy that lets it open sessions, and shows the key once. A step that fails after the key
 * exists is named on the result screen, and the steps after it are skipped. Nothing can read the key back afterwards, so it stays on screen until
 * the user closes it.
 */
function RegisterMcpDrawer({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const invalidateKeys = useInvalidateByIds("apiKeyList");
  const invalidatePolicies = useInvalidateByIds("listAccessPolicies");
  const createKey = useMutation({
    ...apiKeyCreateMutation(),
    onSuccess: invalidateKeys,
  });
  const invalidateIdentities = useInvalidateByIds("listSshIdentities");
  const createIdentity = useMutation({
    ...createApiKeySshIdentityMutation(),
    onSuccess: invalidateIdentities,
  });
  const createPolicy = useMutation({
    ...createAccessPolicyMutation(),
    onSuccess: invalidatePolicies,
  });
  const legacy = useNamespaceLegacy();
  const {
    control,
    handleSubmit,
    setError,
    clearErrors,
    formState: { isValid, isSubmitting, errors },
  } = useDrawerForm(open, registerMcpSchema, REGISTER_MCP_DEFAULTS);
  const run = useWatch({ control, name: "run" });
  const reach = useWatch({ control, name: "reach" });
  const [generatedKey, setGeneratedKey] = useState("");
  const [grantError, setGrantError] = useState("");
  const [sshSetup, setSshSetup] = useState<{ name: string } | undefined>();

  useResetOnOpen(open, () => {
    setGeneratedKey("");
    setGrantError("");
    setSshSetup(undefined);
  });

  const runs = legacy === false && run;

  const onValid = async (values: RegisterMcpFormValues) => {
    clearErrors("root");
    const submitted = { ...values, run: runs };

    let created;
    try {
      created = await createKey.mutateAsync({
        body: buildRegisterMcpKeyBody(submitted),
      });
    } catch (err) {
      if (isSdkError(err) && err.status === 400) {
        setError("name", { message: KEY_NAME_HINT });
      } else {
        setError("root", {
          message: "Failed to register MCP connection. The name may already exist.",
        });
      }
      return;
    }

    setGeneratedKey(created.key);

    const identity = buildRegisterMcpIdentityBody(submitted);
    if (!identity) return;

    try {
      await createIdentity.mutateAsync({
        path: { name: created.name },
        body: identity,
      });
    } catch {
      setGrantError(
        "The connection was registered, but its SSH key could not be enrolled. Add it in SSH Identities, then add an access policy for the key.",
      );
      return;
    }

    const policy = buildRegisterMcpPolicyBody(submitted, created.id);
    if (!policy) return;

    setSshSetup({ name: created.name });

    try {
      await createPolicy.mutateAsync({ body: policy });
    } catch {
      setGrantError(
        "The connection was registered, but its access policy could not be created. Add one in Access Policies.",
      );
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={<SparklesIcon />}
      title={generatedKey ? "MCP Connection Ready" : "Register MCP Connection"}
      description="An MCP connection is an API key an AI client authenticates with."
      footer={
        generatedKey ? (
          <Button variant="primary" onClick={onClose}>
            Done
          </Button>
        ) : (
          <>
            <Button variant="ghost" onClick={onClose}>
              Cancel
            </Button>
            <Button
              variant="primary"
              onClick={() => void handleSubmit(onValid)()}
              disabled={!isValid || isSubmitting}
              loading={isSubmitting}
              icon={<SparklesIcon className="w-4 h-4" strokeWidth={2} />}
            >
              Register
            </Button>
          </>
        )
      }
    >
      {generatedKey ? (
        <div className="space-y-5">
          <div className="flex items-start gap-3 bg-accent-green/[0.06] border border-accent-green/20 rounded-xl px-4 py-3.5">
            <CheckIcon className="w-5 h-5 text-accent-green shrink-0 mt-0.5" />
            <div>
              <p className="text-sm font-medium text-text-primary">
                Connection registered
              </p>
              <p className="text-2xs text-text-muted mt-0.5">
                Copy the configuration now. The key won't be shown again.
              </p>
            </div>
          </div>
          <FormRootError message={grantError} />
          <McpConfigPanel apiKey={generatedKey} ssh={sshSetup} />
        </div>
      ) : (
        <form
          onSubmit={(e) => void handleSubmit(onValid)(e)}
          className="space-y-5"
        >
          <FormInputField
            name="name"
            control={control}
            id="register-mcp-name"
            label="Name"
            placeholder="e.g. claude-desktop"
            maxLength={KEY_NAME_MAX_LENGTH}
          />
          <fieldset className="space-y-3">
            <legend className="text-xs font-semibold text-text-secondary uppercase tracking-wider mb-2">
              What it can do
            </legend>
            <CheckboxField
              id="register-mcp-read"
              label="Read the fleet"
              description="List devices and sessions, and read the namespace."
              checked
              disabled
              onChange={() => undefined}
            />
            {legacy === false && (
              <FormCheckboxField
                name="run"
                control={control}
                id="register-mcp-run"
                label="Run commands on devices"
                description="Sign in to devices over SSH with a key kept on the machine the AI client runs on."
              />
            )}
            {runs && (
              <div className="ml-7 space-y-4 border-l border-border pl-4">
                <FormRadioGroupField
                  name="reach"
                  control={control}
                  label="On"
                  containerClassName="flex flex-wrap gap-1.5"
                >
                  <RadioPill value="all" label="Any device" />
                  <RadioPill value="tags" label="Devices tagged" />
                </FormRadioGroupField>
                {reach === "tags" && (
                  <FormTagsSelector
                    name="tags"
                    control={control}
                    id="register-mcp-tags"
                    label="Tags"
                  />
                )}
                <FormInputField
                  name="logins"
                  control={control}
                  id="register-mcp-logins"
                  label="As these Unix logins"
                  placeholder="e.g. deploy, readonly"
                />
                <FormTextareaField
                  name="publicKey"
                  control={control}
                  id="register-mcp-public-key"
                  label="Public key"
                  rows={3}
                  placeholder="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5..."
                  className="font-mono text-xs"
                />
                <p className="text-2xs text-text-muted leading-relaxed">
                  The AI client signs in over SSH with the private half of this
                  key, on these devices as these logins, and nowhere else.
                </p>
              </div>
            )}
            <FormCheckboxField
              name="manage"
              control={control}
              id="register-mcp-manage"
              label="Manage the fleet"
              description="Remove devices."
            />
          </fieldset>
          <FormRadioGroupField
            name="expiresIn"
            control={control}
            label="Expiration"
            containerClassName="flex flex-wrap gap-1.5"
          >
            {EXPIRY_OPTIONS.map((opt) => (
              <RadioPill
                key={opt.value}
                value={String(opt.value)}
                label={opt.label}
              />
            ))}
          </FormRadioGroupField>
          <FormRootError message={errors.root?.message} />
        </form>
      )}
    </Modal>
  );
}

export default RegisterMcpDrawer;
