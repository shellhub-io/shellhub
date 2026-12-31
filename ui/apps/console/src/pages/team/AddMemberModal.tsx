import { CheckCircleIcon, UserPlusIcon } from "@heroicons/react/24/outline";
import { Card, Button } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { useWatch } from "react-hook-form";
import { isSdkError } from "@/api/errors";
import CopyableValue from "@/components/common/CopyableValue";
import FormRootError from "@/components/common/fields/FormRootError";
import { FormInputField } from "@/components/common/fields/rhf";
import Modal from "@/components/common/Modal";
import ObjectName from "@/components/common/ObjectName";
import { features } from "@/edition";
import { useDiscardGuard } from "@/hooks/useDiscardGuard";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { useGenerateInvitationLink } from "@/hooks/useInvitationRequests";
import { useCurrentNamespace } from "@/hooks/useNamespaceRequests";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { useFriendly } from "@/stores/interfaceStore";
import { FormRoleSelector } from "./constants";
import {
  addMemberSchema,
  ADD_MEMBER_DEFAULTS,
  buildAddMemberBody,
  type AddMemberFormValues,
} from "./schemas";

interface AddMemberModalProps {
  open: boolean;
  onClose: () => void;
  tenantId: string;
}

/**
 * Invites someone to the namespace. On cloud the invitation is emailed; elsewhere there is no
 * mail, so the link is shown to be passed on by hand.
 */
function AddMemberModal({ open, onClose, tenantId }: AddMemberModalProps) {
  const friendly = useFriendly();
  const { namespace } = useCurrentNamespace();
  const generateLink = useGenerateInvitationLink();
  const emailDelivery = features().selfService;
  const form = useDrawerForm(open, addMemberSchema, ADD_MEMBER_DEFAULTS);
  const {
    control,
    handleSubmit,
    setError,
    clearErrors,
    formState: { isValid, isSubmitting, isDirty, errors },
  } = form;

  const email = useWatch({ control, name: "email" });
  const role = useWatch({ control, name: "role" });
  const trimmedEmail = (email ?? "").trim();

  const [generatedLink, setGeneratedLink] = useState("");
  const [addedDirectly, setAddedDirectly] = useState(false);

  useResetOnOpen(open, () => {
    setGeneratedLink("");
    setAddedDirectly(false);
  });

  const onValid = async (values: AddMemberFormValues) => {
    clearErrors("root");
    try {
      const result = await generateLink.mutateAsync({
        path: { tenant: tenantId },
        body: buildAddMemberBody(values),
      });
      const link = result.link ?? "";
      if (link) setGeneratedLink(link);
      else setAddedDirectly(true);
    } catch (err) {
      const defaultMessage = "Failed to send invitation. Please try again.";

      if (!isSdkError(err)) {
        setError("root", { message: defaultMessage });
        return;
      }

      const sdkErrorHandlers: Partial<
        Record<number, { name: "email" | "root"; message: string }>
      > = {
        400: { name: "email", message: "Invalid email or role." },
        403: {
          name: "root",
          message: "You don't have permission to invite members.",
        },
        404: { name: "email", message: "No account exists for this email." },
        409: {
          name: "email",
          message: "This user is already a member or has a pending invitation.",
        },
      };

      const sdkError = sdkErrorHandlers[err.status] ?? {
        name: "root",
        message: defaultMessage,
      };

      setError(sdkError.name, { message: sdkError.message });
    }
  };

  const done = !!generatedLink || addedDirectly;

  const { requestClose, prompt } = useDiscardGuard({
    open,
    dirty: isDirty && !isSubmitting && !done,
    onClose,
  });

  return (
    <>
      <Modal
        open={open}
        onClose={requestClose}
        icon={addedDirectly ? <CheckCircleIcon /> : <UserPlusIcon />}
        iconColor={addedDirectly ? "green" : "primary"}
        title={
          addedDirectly
            ? "Member added"
            : done
              ? "Invitation link"
              : friendly
                ? `Invite people to ${namespace?.name ?? "this namespace"}`
                : "Add member"
        }
        description={
          addedDirectly ? (
            <>
              <ObjectName>{trimmedEmail}</ObjectName> is a member now.
            </>
          ) : done ? (
            <>
              The invitation for <ObjectName>{trimmedEmail}</ObjectName> is
              ready.
            </>
          ) : friendly ? (
            "They get their own login, so nobody shares a password."
          ) : (
            "Invite someone to this namespace by email."
          )
        }
        footer={
          done ? (
            <Button onClick={onClose}>Done</Button>
          ) : (
            <>
              <Button variant="ghost" onClick={requestClose}>
                Cancel
              </Button>
              <Button
                onClick={() => void handleSubmit(onValid)()}
                disabled={!isValid}
                loading={isSubmitting}
              >
                {friendly ? "Invite" : "Add Member"}
              </Button>
            </>
          )
        }
      >
        {addedDirectly ? (
          <Card className="rounded-lg px-3.5 py-3 flex items-center gap-3">
            <CheckCircleIcon className="w-5 h-5 text-accent-green shrink-0" />
            <p className="text-xs text-text-secondary leading-relaxed">
              This person already has a ShellHub account, so we added them to
              the namespace as{" "}
              <span className="font-medium text-text-primary">{role}</span>{" "}
              right away.
            </p>
          </Card>
        ) : done ? (
          <div className="space-y-3">
            <CopyableValue
              label="Invitation link"
              value={generatedLink}
              showLabel
            />
            <p className="text-2xs text-text-muted leading-relaxed">
              {emailDelivery ? (
                <>
                  We emailed the invitation to{" "}
                  <span className="font-mono text-text-secondary">
                    {trimmedEmail}
                  </span>
                  . Share this link too if you'd rather send it yourself. It
                  works only for this address and expires in 7 days.
                </>
              ) : (
                <>
                  Send it to{" "}
                  <span className="font-mono text-text-secondary">
                    {trimmedEmail}
                  </span>{" "}
                  to join the namespace. The link works only for this address
                  and expires in 7 days.
                </>
              )}
            </p>
          </div>
        ) : (
          <form
            onSubmit={(e) => void handleSubmit(onValid)(e)}
            className="space-y-5"
          >
            <FormInputField
              name="email"
              control={control}
              id="add-member-email"
              label="Email"
              type="email"
              placeholder="user@example.com"
            />

            <FormRoleSelector name="role" control={control} />

            <FormRootError message={errors.root?.message} />
          </form>
        )}
      </Modal>
      {prompt}
    </>
  );
}

export default AddMemberModal;
