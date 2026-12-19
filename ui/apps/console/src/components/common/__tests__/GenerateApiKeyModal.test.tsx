import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { z } from "zod";
import GenerateApiKeyModal from "@/components/common/GenerateApiKeyModal";
import FormInputField from "@/components/common/fields/rhf/FormInputField";
import { useDrawerForm } from "@/hooks/useDrawerForm";
import { createTestWrapper } from "@/tests/wrapper";

const schema = z.object({ name: z.string().min(1) });

type Values = z.infer<typeof schema>;

function Harness({
  open = true,
  onClose = vi.fn(),
  generate,
}: {
  open?: boolean;
  onClose?: () => void;
  generate: (values: Values) => Promise<string>;
}) {
  const form = useDrawerForm(open, schema, { name: "" });

  return (
    <GenerateApiKeyModal
      open={open}
      onClose={onClose}
      form={form}
      generate={generate}
      onGenerateError={() =>
        form.setError("root", { message: "Could not generate." })
      }
      title="Generate test key"
      description="A key under test."
      submitLabel="Create"
      revealTitle="Test Key Generated"
      revealLabel="Your Test Key"
    >
      <FormInputField
        name="name"
        control={form.control}
        id="test-key-name"
        label="Name"
      />
    </GenerateApiKeyModal>
  );
}

describe("GenerateApiKeyModal", () => {
  it("passes the form values to generate and reveals the key it resolves to", async () => {
    const user = userEvent.setup();
    const generate = vi.fn().mockResolvedValue("secret-value");
    const onClose = vi.fn();

    render(<Harness generate={generate} onClose={onClose} />, {
      wrapper: createTestWrapper(),
    });

    await user.type(screen.getByLabelText("Name"), "ci");
    await user.click(screen.getByRole("button", { name: "Create" }));

    expect(await screen.findByText("secret-value")).toBeInTheDocument();
    expect(generate).toHaveBeenCalledWith({ name: "ci" });
    expect(screen.getByText("Test Key Generated")).toBeInTheDocument();
    expect(screen.getByText("Your Test Key")).toBeInTheDocument();
    expect(screen.queryByLabelText("Name")).not.toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Done" }));
    expect(onClose).toHaveBeenCalledOnce();
  });

  it("keeps the submit button disabled until the form is valid", async () => {
    const user = userEvent.setup();

    render(<Harness generate={vi.fn()} />, { wrapper: createTestWrapper() });

    expect(screen.getByRole("button", { name: "Create" })).toBeDisabled();
    await user.type(screen.getByLabelText("Name"), "ci");
    expect(screen.getByRole("button", { name: "Create" })).toBeEnabled();
  });

  it("hands a failure to onGenerateError and clears its root error on the next attempt", async () => {
    const user = userEvent.setup();
    const generate = vi
      .fn()
      .mockRejectedValueOnce(new Error("boom"))
      .mockImplementationOnce(() => new Promise<string>(() => {}));

    render(<Harness generate={generate} />, { wrapper: createTestWrapper() });

    await user.type(screen.getByLabelText("Name"), "ci");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(await screen.findByText("Could not generate.")).toBeInTheDocument();

    await user.type(screen.getByLabelText("Name"), "-2");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(screen.queryByText("Could not generate.")).not.toBeInTheDocument();
  });

  it("forgets the revealed key when it opens again", async () => {
    const user = userEvent.setup();
    const generate = vi.fn().mockResolvedValue("secret-value");

    const { rerender } = render(<Harness generate={generate} />, {
      wrapper: createTestWrapper(),
    });

    await user.type(screen.getByLabelText("Name"), "ci");
    await user.click(screen.getByRole("button", { name: "Create" }));
    await screen.findByText("secret-value");

    rerender(<Harness open={false} generate={generate} />);
    rerender(<Harness generate={generate} />);

    expect(screen.queryByText("secret-value")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Name")).toHaveValue("");
  });

  it("asks before Cancel throws away a typed name", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();

    render(<Harness generate={vi.fn()} onClose={onClose} />, {
      wrapper: createTestWrapper(),
    });

    await user.type(screen.getByLabelText("Name"), "ci");
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    expect(
      await screen.findByRole("dialog", { name: "Discard changes?" }),
    ).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });
});
