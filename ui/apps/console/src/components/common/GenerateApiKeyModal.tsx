import { useState, type ReactNode } from "react";
import type { FieldValues, UseFormReturn } from "react-hook-form";
import { KeyIcon } from "@heroicons/react/24/outline";
import FormModal from "@/components/common/FormModal";
import SecretReveal from "@/components/common/SecretReveal";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";

interface GenerateApiKeyModalProps<T extends FieldValues> {
  open: boolean;
  onClose: () => void;
  form: UseFormReturn<T>;
  generate: (values: T) => Promise<string>;
  onGenerateError: (err: unknown) => void;
  title: string;
  description: string;
  submitLabel: string;
  revealTitle: string;
  revealLabel: string;
  children: ReactNode;
}

/**
 * GenerateApiKeyModal creates an API key through `generate` and, once the request succeeds,
 * replaces the form with the secret it resolved to. The secret is readable only there, and it is
 * forgotten when the modal opens again. A rejected `generate` goes to `onGenerateError`, which
 * sets the form errors; the root error is cleared before each attempt. The caller owns the form
 * and renders its fields as `children`.
 */
export default function GenerateApiKeyModal<T extends FieldValues>({
  open,
  onClose,
  form,
  generate,
  onGenerateError,
  title,
  description,
  submitLabel,
  revealTitle,
  revealLabel,
  children,
}: GenerateApiKeyModalProps<T>) {
  const [generatedKey, setGeneratedKey] = useState("");

  useResetOnOpen(open, () => setGeneratedKey(""));

  const onValid = async (values: T) => {
    form.clearErrors("root");
    try {
      setGeneratedKey(await generate(values));
    } catch (err) {
      onGenerateError(err);
    }
  };

  return (
    <FormModal
      form={form}
      onSubmit={onValid}
      open={open}
      onClose={onClose}
      icon={<KeyIcon />}
      title={title}
      description={description}
      submitLabel={submitLabel}
      submittingLabel={submitLabel}
      submitIcon={<KeyIcon className="w-4 h-4" strokeWidth={2} />}
      successContent={
        generatedKey ? (
          <SecretReveal
            title={revealTitle}
            note="Copy this key now. You won't be able to see it again."
            label={revealLabel}
            value={generatedKey}
          />
        ) : undefined
      }
    >
      {children}
    </FormModal>
  );
}
