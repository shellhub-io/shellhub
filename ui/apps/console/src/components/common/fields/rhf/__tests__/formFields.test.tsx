import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useEffect, type ReactElement } from "react";
import { useForm, type Control, type FieldValues } from "react-hook-form";
import FormInputField from "@/components/common/fields/rhf/FormInputField";
import FormPasswordField from "@/components/common/fields/rhf/FormPasswordField";
import FormCheckboxField from "@/components/common/fields/rhf/FormCheckboxField";

interface TextFormValues extends FieldValues {
  value: string;
}

type TextFieldRenderer = (props: {
  control: Control<TextFormValues>;
  label: string;
  onValueChange?: (v: string) => void;
}) => ReactElement;

const TEXT_CASES: { name: string; label: string; render: TextFieldRenderer }[] =
  [
    {
      name: "FormInputField",
      label: "Username",
      render: ({ control, label, onValueChange }) => (
        <FormInputField<TextFormValues>
          name="value"
          control={control}
          id="value"
          label={label}
          onValueChange={onValueChange}
        />
      ),
    },
    {
      name: "FormPasswordField",
      label: "Password",
      render: ({ control, label, onValueChange }) => (
        <FormPasswordField<TextFormValues>
          name="value"
          control={control}
          id="value"
          label={label}
          onValueChange={onValueChange}
        />
      ),
    },
  ];

function TextForm({
  render: renderField,
  label,
  defaultValue = "",
  onValueChange,
}: {
  render: TextFieldRenderer;
  label: string;
  defaultValue?: string;
  onValueChange?: (v: string) => void;
}) {
  const { control } = useForm<TextFormValues>({
    defaultValues: { value: defaultValue },
  });

  return renderField({ control, label, onValueChange });
}

function TextFormWithFieldError({
  render: renderField,
  label,
  message,
}: {
  render: TextFieldRenderer;
  label: string;
  message: string;
}) {
  const { control, setError } = useForm<TextFormValues>({
    defaultValues: { value: "" },
  });

  useEffect(() => {
    setError("value", { message });
  }, [setError, message]);

  return renderField({ control, label });
}

describe.each(TEXT_CASES)(
  "$name (RHF adapter contract)",
  ({ label, render: renderField }) => {
    it("binds the initial value from the form state into the input", () => {
      render(
        <TextForm render={renderField} label={label} defaultValue="preset" />,
      );

      expect(screen.getByLabelText(label)).toHaveValue("preset");
    });

    it("surfaces fieldState.error.message via the underlying field", async () => {
      render(
        <TextFormWithFieldError
          render={renderField}
          label={label}
          message="This field is required"
        />,
      );

      expect(
        await screen.findByText("This field is required"),
      ).toBeInTheDocument();
    });

    it("calls onValueChange on each edit, forwarding the current field value", async () => {
      const onValueChange = vi.fn();
      const user = userEvent.setup();

      render(
        <TextForm
          render={renderField}
          label={label}
          onValueChange={onValueChange}
        />,
      );

      await user.type(screen.getByLabelText(label), "hi");

      expect(onValueChange).toHaveBeenCalledTimes(2);
      expect(onValueChange).toHaveBeenNthCalledWith(1, "h");
      expect(onValueChange).toHaveBeenNthCalledWith(2, "hi");
    });
  },
);

function InputFormWithErrorOverride({ error }: { error: string }) {
  const { control, setError } = useForm<TextFormValues>({
    defaultValues: { value: "" },
  });

  useEffect(() => {
    setError("value", { message: "Field-state error" });
  }, [setError]);

  return (
    <FormInputField<TextFormValues>
      name="value"
      control={control}
      id="value"
      label="Username"
      error={error}
    />
  );
}

describe("FormInputField error override", () => {
  it("takes precedence over the fieldState error", () => {
    render(<InputFormWithErrorOverride error="Override error" />);

    expect(screen.getByText("Override error")).toBeInTheDocument();
    expect(screen.queryByText("Field-state error")).not.toBeInTheDocument();
  });

  it("hides the fieldState error when the override is an empty string", () => {
    render(<InputFormWithErrorOverride error="" />);

    expect(screen.queryByText("Field-state error")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Username")).not.toHaveAttribute(
      "aria-invalid",
    );
  });
});

interface CheckboxFormValues extends FieldValues {
  agree: boolean;
}

function CheckboxForm({ defaultValue = false }: { defaultValue?: boolean }) {
  const { control } = useForm<CheckboxFormValues>({
    defaultValues: { agree: defaultValue },
  });

  return (
    <FormCheckboxField
      name="agree"
      control={control}
      id="agree"
      label="I agree"
    />
  );
}

function CheckboxFormWithFieldError({ message }: { message: string }) {
  const { control, setError } = useForm<CheckboxFormValues>({
    defaultValues: { agree: false },
  });

  useEffect(() => {
    setError("agree", { message });
  }, [setError, message]);

  return (
    <FormCheckboxField
      name="agree"
      control={control}
      id="agree"
      label="I agree"
    />
  );
}

describe("FormCheckboxField (RHF adapter contract)", () => {
  it("binds the checked state from the form default value (true)", () => {
    render(<CheckboxForm defaultValue />);

    expect(screen.getByLabelText("I agree")).toBeChecked();
  });

  it("toggles the checkbox on click (two-way binding)", async () => {
    const user = userEvent.setup();
    render(<CheckboxForm defaultValue={false} />);

    const checkbox = screen.getByLabelText("I agree");
    expect(checkbox).not.toBeChecked();

    await user.click(checkbox);
    expect(checkbox).toBeChecked();

    await user.click(checkbox);
    expect(checkbox).not.toBeChecked();
  });

  it("surfaces fieldState.error.message via the underlying field", async () => {
    render(<CheckboxFormWithFieldError message="You must agree to continue" />);

    expect(
      await screen.findByText("You must agree to continue"),
    ).toBeInTheDocument();
  });
});
