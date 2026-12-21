import { render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import CreateUserModal from "../CreateUserModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

const Wrapper = createTestWrapper();
const createSpy = vi.fn();

function renderModal(
  overrides: Partial<{ open: boolean; onClose: () => void }> = {},
) {
  const defaults = { open: true, onClose: vi.fn() };
  const props = { ...defaults, ...overrides };
  return {
    onClose: props.onClose,
    ...render(<CreateUserModal {...props} />, { wrapper: Wrapper }),
  };
}

async function fillForm(
  user: UserEvent,
  {
    name = "Alice",
    username = "alice",
    email = "alice@example.com",
    password = "pass123",
  }: Partial<{
    name: string;
    username: string;
    email: string;
    password: string;
  }> = {},
) {
  if (name) await user.type(screen.getByLabelText(/^name$/i), name);
  if (username) await user.type(screen.getByLabelText(/^username$/i), username);
  if (email) await user.type(screen.getByLabelText(/^email$/i), email);
  if (password) await user.type(screen.getByLabelText(/^password$/i), password);
}

function submitButton() {
  return screen.getByRole("button", { name: /create user/i });
}

function setCreateError(status: number) {
  server.use(
    http.post("*/admin/api/users", () => HttpResponse.json({}, { status })),
  );
}

describe("CreateUserModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    createSpy.mockReset();
    server.use(
      http.post("*/admin/api/users", async ({ request }) => {
        createSpy({ body: await request.json() });
        return HttpResponse.json({});
      }),
    );
  });

  describe("form enabling", () => {
    it("enables submit when all required fields are filled", async () => {
      const user = userEvent.setup();
      renderModal();
      await fillForm(user);
      expect(submitButton()).not.toBeDisabled();
    });

    it.each(["name", "username", "email", "password"] as const)(
      "keeps submit disabled when %s is missing",
      async (field) => {
        const user = userEvent.setup();
        renderModal();
        await fillForm(user, { [field]: "" });
        expect(submitButton()).toBeDisabled();
      },
    );
  });

  describe("namespace limit controls", () => {
    it("shows the disable toggle and the max namespaces input once the limit is enabled", async () => {
      const user = userEvent.setup();
      renderModal();
      await user.click(screen.getByLabelText(/set namespace creation limit/i));
      expect(
        screen.getByLabelText(/disable namespace creation/i),
      ).toBeInTheDocument();
      expect(screen.getByLabelText(/max namespaces/i)).toBeInTheDocument();
    });

    it("hides max namespaces input when 'Disable namespace creation' is checked", async () => {
      const user = userEvent.setup();
      renderModal();
      await user.click(screen.getByLabelText(/set namespace creation limit/i));
      await user.click(screen.getByLabelText(/disable namespace creation/i));
      expect(
        screen.queryByLabelText(/max namespaces/i),
      ).not.toBeInTheDocument();
    });
  });

  describe("submit — success", () => {
    it("posts the form values and closes the modal", async () => {
      const user = userEvent.setup();
      const { onClose } = renderModal();
      await fillForm(user);

      await user.click(submitButton());

      await waitFor(() => {
        expect(createSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({
              name: "Alice",
              username: "alice",
              email: "alice@example.com",
              password: "pass123",
              admin: false,
            }),
          }),
        );
      });
      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });

    it("sends max_namespaces as -1 when the limit is not enabled", async () => {
      const user = userEvent.setup();
      renderModal();
      await fillForm(user);

      await user.click(submitButton());

      await waitFor(() => {
        expect(createSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({ max_namespaces: -1 }),
          }),
        );
      });
    });

    it("sends max_namespaces as 0 when namespace creation is disabled", async () => {
      const user = userEvent.setup();
      renderModal();
      await fillForm(user);

      await user.click(screen.getByLabelText(/set namespace creation limit/i));
      await user.click(screen.getByLabelText(/disable namespace creation/i));
      await user.click(submitButton());

      await waitFor(() => {
        expect(createSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({ max_namespaces: 0 }),
          }),
        );
      });
    });
  });

  describe("submit — error handling", () => {
    it.each([
      [409, /already exists/i],
      [400, /failed to create user/i],
    ])("a %i response reports '%s'", async (status, message) => {
      const user = userEvent.setup();
      setCreateError(status);
      renderModal();
      await fillForm(user);

      await user.click(submitButton());

      expect(await screen.findByText(message)).toBeInTheDocument();
    });

    it("shows generic error for unexpected failures", async () => {
      const user = userEvent.setup();
      server.use(http.post("*/admin/api/users", () => HttpResponse.error()));
      renderModal();
      await fillForm(user);

      await user.click(submitButton());

      expect(
        await screen.findByText(/failed to create user/i),
      ).toBeInTheDocument();
    });
  });

  describe("client-side validation", () => {
    it.each([
      [/^username$/i, "Alice", null],
      [/^email$/i, "not-an-email", /enter a valid email address/i],
      [/^password$/i, "abc", /5–32 characters/i],
    ] as const)(
      "marks %s invalid on blur and reports %s",
      async (label, value, message) => {
        const user = userEvent.setup();
        renderModal();
        const input = screen.getByLabelText(label);
        await user.type(input, value);
        await user.tab();
        expect(input).toHaveAttribute("aria-invalid", "true");
        if (message)
          expect(await screen.findByText(message)).toBeInTheDocument();
      },
    );

    it("blocks submit when fields are non-empty but format is invalid", async () => {
      const user = userEvent.setup();
      renderModal();
      await fillForm(user, {
        username: "Alice",
        email: "bad",
        password: "abc",
      });

      const submit = submitButton();
      expect(submit).toBeDisabled();
      await user.click(submit);

      expect(createSpy).not.toHaveBeenCalled();
      expect(screen.getByLabelText(/^username$/i)).toHaveAttribute(
        "aria-invalid",
        "true",
      );
      expect(screen.getByLabelText(/^email$/i)).toHaveAttribute(
        "aria-invalid",
        "true",
      );
      expect(screen.getByLabelText(/^password$/i)).toHaveAttribute(
        "aria-invalid",
        "true",
      );
    });

    it("clears the invalid state when the user edits the field to a valid value", async () => {
      const user = userEvent.setup();
      renderModal();
      const usernameInput = screen.getByLabelText(/^username$/i);
      await user.type(usernameInput, "Alice");
      await user.tab();
      expect(usernameInput).toHaveAttribute("aria-invalid", "true");

      await user.clear(usernameInput);
      await user.type(usernameInput, "alice");
      expect(usernameInput).not.toHaveAttribute("aria-invalid");
    });
  });

  describe("state reset on reopen", () => {
    it("clears the name field when closed then reopened", async () => {
      const user = userEvent.setup();
      const { rerender } = renderModal();
      await user.type(screen.getByLabelText(/^name$/i), "Alice");

      rerender(<CreateUserModal open={false} onClose={vi.fn()} />);
      rerender(<CreateUserModal open={true} onClose={vi.fn()} />);

      expect(screen.getByLabelText(/^name$/i)).toHaveValue("");
    });

    it("clears any error when closed then reopened", async () => {
      const user = userEvent.setup();
      server.use(http.post("*/admin/api/users", () => HttpResponse.error()));
      const { rerender } = renderModal();
      await fillForm(user);
      await user.click(submitButton());
      await screen.findByRole("alert");

      rerender(<CreateUserModal open={false} onClose={vi.fn()} />);
      rerender(<CreateUserModal open={true} onClose={vi.fn()} />);

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
  });
});
