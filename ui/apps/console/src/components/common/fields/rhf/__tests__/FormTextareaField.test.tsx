import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { useEffect } from "react";
import { useForm, type FieldValues } from "react-hook-form";
import FormTextareaField from "@/components/common/fields/rhf/FormTextareaField";

interface TextareaFormValues extends FieldValues {
  notes: string;
}

function TextareaForm({
  defaultValue = "",
  message,
}: {
  defaultValue?: string;
  message?: string;
}) {
  const { control, setError } = useForm<TextareaFormValues>({
    defaultValues: { notes: defaultValue },
  });

  useEffect(() => {
    if (message) setError("notes", { message });
  }, [setError, message]);

  return (
    <FormTextareaField<TextareaFormValues>
      name="notes"
      control={control}
      id="notes"
      label="Notes"
    />
  );
}

describe("FormTextareaField (RHF adapter contract)", () => {
  it("binds the initial value from the form state into the textarea", () => {
    render(<TextareaForm defaultValue="pre-filled content" />);

    expect(screen.getByLabelText("Notes")).toHaveValue("pre-filled content");
  });

  it("sets aria-invalid to true when an error is present", async () => {
    render(<TextareaForm message="Required" />);

    const textarea = await screen.findByLabelText("Notes");

    expect(textarea).toHaveAttribute("aria-invalid", "true");
  });

  it("omits aria-invalid when there is no error", () => {
    render(<TextareaForm />);

    expect(screen.getByLabelText("Notes")).not.toHaveAttribute("aria-invalid");
  });

  it("sets aria-describedby to the error element id when an error is present", async () => {
    render(<TextareaForm message="Required" />);

    const textarea = await screen.findByLabelText("Notes");

    expect(textarea).toHaveAttribute("aria-describedby", "notes-error");
  });
});
