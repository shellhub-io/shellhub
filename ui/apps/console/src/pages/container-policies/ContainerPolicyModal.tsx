import {
  ChevronRightIcon,
  ExclamationTriangleIcon,
  LockClosedIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Button, Callout } from "@shellhub/design-system/primitives";
import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { useController } from "react-hook-form";
import { isSdkError } from "@/api/errors";
import {
  createContainerPolicyMutation,
  updateContainerPolicyMutation,
  type ContainerPolicy,
} from "@/client";
import FormRootError from "@/components/common/fields/FormRootError";
import { FormInputField } from "@/components/common/fields/rhf";
import SourceIpInput from "@/components/common/fields/SourceIpInput";
import Modal from "@/components/common/Modal";
import DevicesField from "@/components/policies/DevicesField";
import SubjectPicker from "@/components/policies/SubjectPicker";
import SwitchCard from "@/components/policies/SwitchCard";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import { NAME_MAX_LENGTH } from "@/utils/validation";
import {
  buildContainerPolicyBody,
  buildContainerPolicyDefaults,
  containerPolicySchema,
  offersHostAccess,
  type ContainerPolicyFormValues,
} from "./containerPolicySchema";
import CoveragePreview from "./CoveragePreview";
import { projectsOf, suggestedLabels } from "./labelMatching";
import LabelsInput from "./LabelsInput";
import OperationsField from "./OperationsField";
import { useVisibleContainers } from "./useVisibleContainers";

/**
 * Creates a container policy, or edits the one given.
 */
export default function ContainerPolicyModal({
  open,
  editPolicy,
  onClose,
}: {
  open: boolean;
  editPolicy: ContainerPolicy | null;
  onClose: () => void;
}) {
  const isEdit = !!editPolicy;
  const onSuccess = useInvalidateByIds("listContainerPolicies");
  const createPolicy = useMutation({
    ...createContainerPolicyMutation(),
    onSuccess,
  });
  const updatePolicy = useMutation({
    ...updateContainerPolicyMutation(),
    onSuccess,
  });

  const {
    control,
    handleSubmit,
    setError,
    clearErrors,
    formState: { isValid, isSubmitting, errors },
  } = useDrawerForm(
    open,
    containerPolicySchema,
    buildContainerPolicyDefaults(editPolicy),
  );
  const { field: subject } = useController({ name: "subject", control });
  const { field: hosts } = useController({ name: "hosts", control });
  const { field: sourceIp } = useController({ name: "sourceIp", control });
  const { field: labels, fieldState: labelsState } = useController({
    name: "labels",
    control,
  });
  const { field: operations } = useController({ name: "operations", control });
  const { field: hostAccess } = useController({ name: "hostAccess", control });

  const visible = useVisibleContainers(open, hosts.value);

  const [labelDraftInvalid, setLabelDraftInvalid] = useState(false);
  const [sourceIpDraftInvalid, setSourceIpDraftInvalid] = useState(false);
  const [showsMore, setShowsMore] = useState(false);
  const [fieldsKey, setFieldsKey] = useState(0);
  useResetOnOpen(open, () => {
    setLabelDraftInvalid(false);
    setSourceIpDraftInvalid(false);
    setShowsMore(!!editPolicy?.source_ip.length);
    setFieldsKey((k) => k + 1);
  });

  const onValid = async (submitted: ContainerPolicyFormValues) => {
    clearErrors("root");
    const body = buildContainerPolicyBody(submitted);
    try {
      if (editPolicy) {
        await updatePolicy.mutateAsync({ path: { id: editPolicy.id }, body });
      } else {
        await createPolicy.mutateAsync({ body });
      }
      onClose();
    } catch (err) {
      setError("root", {
        message:
          isSdkError(err) && err.status === 403
            ? "Your role cannot manage policies, or the namespace already has 100 container policies."
            : `Failed to ${isEdit ? "save" : "create"} the container policy.`,
      });
    }
  };

  const showsHostAccess = offersHostAccess(operations.value);

  return (
    <Modal
      size="lg"
      open={open}
      onClose={onClose}
      icon={<LockClosedIcon />}
      title={isEdit ? "Edit container policy" : "New container policy"}
      description="Choose which containers someone may use, and what they may do."
      footer={
        <>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button
            onClick={() => void handleSubmit(onValid)()}
            disabled={!isValid || labelDraftInvalid || sourceIpDraftInvalid}
            loading={isSubmitting}
          >
            {isEdit ? "Save Changes" : "Create Policy"}
          </Button>
        </>
      }
    >
      <form
        onSubmit={(e) => void handleSubmit(onValid)(e)}
        className="space-y-5"
      >
        <FormInputField
          name="name"
          control={control}
          id="container-policy-name"
          label="Name"
          placeholder="e.g. Shop support"
          maxLength={NAME_MAX_LENGTH}
        />
        <SubjectPicker
          value={subject.value}
          onChange={subject.onChange}
          manyRoles
        />
        <DevicesField
          key={fieldsKey}
          value={hosts.value}
          onChange={hosts.onChange}
          noun="hosts"
          hint="Which hosts the containers are on."
        />
        <LabelsInput
          key={`labels-${fieldsKey}`}
          values={labels.value}
          onChange={labels.onChange}
          onDraftError={setLabelDraftInvalid}
          error={labelsState.error?.message}
          projects={projectsOf(visible.containers)}
          suggestions={suggestedLabels(visible.containers)}
        />
        <CoveragePreview labels={labels.value} visible={visible} />
        <OperationsField
          value={operations.value}
          onChange={operations.onChange}
        />
        {showsHostAccess && (
          <div className="space-y-2">
            <SwitchCard
              tone="warning"
              icon={<ExclamationTriangleIcon />}
              label="Host access"
              description="Also enter or create containers that reach the machine itself, such as a privileged one or one that mounts a host path."
              checked={hostAccess.value}
              onChange={hostAccess.onChange}
            />
            {hostAccess.value && (
              <Callout variant="warning">
                This amounts to root on every host this policy covers.
              </Callout>
            )}
          </div>
        )}
        <div>
          <button
            type="button"
            aria-expanded={showsMore}
            onClick={() => setShowsMore(!showsMore)}
            className="flex items-center gap-1.5 text-xs font-medium text-text-secondary hover:text-text-primary"
          >
            <ChevronRightIcon
              className={cn(
                "w-3.5 h-3.5 transition-transform",
                showsMore && "rotate-90",
              )}
              strokeWidth={2}
            />
            More options
          </button>
          <div className={cn("mt-3", !showsMore && "hidden")}>
            <SourceIpInput
              key={`ip-${fieldsKey}`}
              id="container-policy-source-ip"
              label="Source IP"
              hint="Only connections from these IPs or ranges."
              values={sourceIp.value}
              onChange={sourceIp.onChange}
              onDraftError={setSourceIpDraftInvalid}
            />
          </div>
        </div>
        <FormRootError message={errors.root?.message} />
      </form>
    </Modal>
  );
}
