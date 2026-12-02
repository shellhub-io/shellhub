import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import { Route } from "react-router-dom";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { renderWithSignInPage } from "@/tests/renderWithSignInPage";
import { mockInfo } from "@/tests/factories";
import { useAuthStore } from "@/stores/authStore";
import type { UserAdminResponse } from "@/client";
import EditUserModal from "../EditUserModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

const Wrapper = createTestWrapper({ initialEntries: ["/admin/users"] });

const mockUser: UserAdminResponse = {
  id: "u1",
  name: "Alice Smith",
  username: "alice",
  email: "alice@example.com",
  admin: false,
  status: "not-confirmed",
  created_at: "2024-01-01T00:00:00Z",
  last_login: "2024-01-01T00:00:00Z",
};

const confirmedUser: UserAdminResponse = {
  ...mockUser,
  status: "confirmed",
};

const userWithoutUsername: UserAdminResponse = {
  ...mockUser,
  username: "",
};

const updateSpy = vi.fn();

function renderModal(
  overrides: Partial<{
    open: boolean;
    onClose: () => void;
    user: UserAdminResponse | null;
  }> = {},
) {
  const defaults = { open: true, onClose: vi.fn(), user: mockUser };
  const props = { ...defaults, ...overrides };
  return {
    onClose: props.onClose,
    ...render(<EditUserModal {...props} />, { wrapper: Wrapper }),
  };
}

describe("EditUserModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    updateSpy.mockReset();
    useAuthStore.setState({ userId: "u2" });
    server.use(
      http.put("*/admin/api/users/:id", async ({ request, params }) => {
        updateSpy({
          path: { id: params.id },
          body: await request.json(),
        });
        return HttpResponse.json({});
      }),
    );
  });

  describe("form enabling", () => {
    it("submit button is enabled when all required fields are filled", async () => {
      renderModal();
      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: /save changes/i }),
        ).not.toBeDisabled(),
      );
    });

    it("disables submit button when name is cleared", async () => {
      const user = userEvent.setup();
      renderModal();
      const nameInput = screen.getByLabelText(/^name$/i);
      await user.clear(nameInput);
      expect(
        screen.getByRole("button", { name: /save changes/i }),
      ).toBeDisabled();
    });

    it("marks the username input required for a user who has one", () => {
      renderModal();

      expect(screen.getByLabelText(/^username$/i)).toBeRequired();
    });

    it("disables submit button when username is cleared", async () => {
      const user = userEvent.setup();
      renderModal();
      await user.clear(screen.getByLabelText(/^username$/i));
      expect(
        screen.getByRole("button", { name: /save changes/i }),
      ).toBeDisabled();
    });

    it("disables submit button when email is cleared", async () => {
      const user = userEvent.setup();
      renderModal();
      await user.clear(screen.getByLabelText(/^email$/i));
      expect(
        screen.getByRole("button", { name: /save changes/i }),
      ).toBeDisabled();
    });
  });

  describe("confirmed checkbox constraint", () => {
    it("confirmed checkbox is disabled for an already-confirmed user", () => {
      renderModal({ user: confirmedUser });
      expect(screen.getByLabelText(/^confirmed$/i)).toBeDisabled();
    });

    it("confirmed checkbox is enabled for a pending (unconfirmed) user", () => {
      renderModal({ user: mockUser });
      expect(screen.getByLabelText(/^confirmed$/i)).not.toBeDisabled();
    });

    it("recognises status='confirmed' as a confirmed user", () => {
      const userWithStatus: UserAdminResponse = {
        ...mockUser,
        status: "confirmed",
      };
      renderModal({ user: userWithStatus });
      expect(screen.getByLabelText(/^confirmed$/i)).toBeDisabled();
    });
  });

  describe("admin checkbox — self-demotion constraint", () => {
    it("admin checkbox is disabled when editing your own admin account", () => {
      useAuthStore.setState({ userId: "u1" });
      const selfAdmin: UserAdminResponse = { ...mockUser, admin: true };
      renderModal({ user: selfAdmin });
      expect(screen.getByLabelText(/^admin user$/i)).toBeDisabled();
    });

    it("admin checkbox is enabled when editing another admin", () => {
      useAuthStore.setState({ userId: "u2" });
      const otherAdmin: UserAdminResponse = { ...mockUser, admin: true };
      renderModal({ user: otherAdmin });
      expect(screen.getByLabelText(/^admin user$/i)).not.toBeDisabled();
    });

    it("admin checkbox is enabled for a non-admin self user", () => {
      useAuthStore.setState({ userId: "u1" });
      const selfNonAdmin: UserAdminResponse = { ...mockUser, admin: false };
      renderModal({ user: selfNonAdmin });
      expect(screen.getByLabelText(/^admin user$/i)).not.toBeDisabled();
    });
  });

  describe("namespace limit controls", () => {
    it("pre-enables namespace limit when max_namespaces is set", () => {
      renderModal({ user: { ...mockUser, max_namespaces: 5 } });
      expect(screen.getByLabelText(/max namespaces/i)).toBeInTheDocument();
    });

    it("pre-checks disable namespace creation when max_namespaces is 0", () => {
      renderModal({ user: { ...mockUser, max_namespaces: 0 } });
      expect(
        screen.getByLabelText(/disable namespace creation/i),
      ).toBeChecked();
    });

    it("hides max namespaces input when disable is checked", async () => {
      const user = userEvent.setup();
      renderModal({ user: { ...mockUser, max_namespaces: 5 } });
      await user.click(screen.getByLabelText(/disable namespace creation/i));
      expect(
        screen.queryByLabelText(/max namespaces/i),
      ).not.toBeInTheDocument();
    });
  });

  describe("submit — success", () => {
    it("calls adminUpdateUser with the correct payload", async () => {
      const user = userEvent.setup();
      renderModal();

      const nameInput = screen.getByLabelText(/^name$/i);
      await user.clear(nameInput);
      await user.type(nameInput, "Alice Updated");

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(updateSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            path: { id: "u1" },
            body: expect.objectContaining({
              name: "Alice Updated",
              username: "alice",
              email: "alice@example.com",
            }),
          }),
        );
      });
    });

    it("calls onClose after successful update", async () => {
      const user = userEvent.setup();
      const { onClose } = renderModal();

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });

    it("sends max_namespaces as -1 when the limit is not enabled", async () => {
      const user = userEvent.setup();
      renderModal({ user: { ...mockUser, max_namespaces: undefined } });

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(updateSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            path: { id: "u1" },
            body: expect.objectContaining({ max_namespaces: -1 }),
          }),
        );
      });
    });

    it.each([
      ["a limit of 5", 5],
      ["namespace creation disabled", 0],
    ])(
      "sends max_namespaces as -1 when the admin unticks %s",
      async (_, maxNamespaces) => {
        const user = userEvent.setup();
        renderModal({ user: { ...mockUser, max_namespaces: maxNamespaces } });

        await user.click(
          screen.getByLabelText(/set namespace creation limit/i),
        );
        await user.click(screen.getByRole("button", { name: /save changes/i }));

        await waitFor(() => {
          expect(updateSpy).toHaveBeenCalledWith(
            expect.objectContaining({
              body: expect.objectContaining({ max_namespaces: -1 }),
            }),
          );
        });
      },
    );
  });

  describe("submit — error handling", () => {
    it("shows conflict error message for 409 responses", async () => {
      const user = userEvent.setup();
      server.use(
        http.put("*/admin/api/users/:id", () =>
          HttpResponse.json({}, { status: 409 }),
        ),
      );
      renderModal();

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(screen.getByText(/already exists/i)).toBeInTheDocument();
      });
    });

    it.each([
      ["disposable", "Use a permanent email address"],
      [
        "must be different from the recovery email",
        "Must be different from the user's recovery email",
      ],
    ])(
      "shows why the server refused the email (%s) beside it",
      async (reason, message) => {
        const user = userEvent.setup();
        server.use(
          http.put("*/admin/api/users/:id", () =>
            HttpResponse.json(
              { message: "bad request", fields: { email: reason } },
              { status: 400 },
            ),
          ),
        );
        renderModal();

        await user.click(screen.getByRole("button", { name: /save changes/i }));

        expect(await screen.findByText(message)).toBeInTheDocument();
        expect(screen.getByLabelText(/^email/i)).toHaveAccessibleDescription(
          expect.stringContaining(message),
        );
        expect(
          screen.queryByText(/failed to update user/i),
        ).not.toBeInTheDocument();
      },
    );

    it("shows generic error for 400 responses", async () => {
      const user = userEvent.setup();
      server.use(
        http.put("*/admin/api/users/:id", () =>
          HttpResponse.json({}, { status: 400 }),
        ),
      );
      renderModal();

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(screen.getByText(/failed to update user/i)).toBeInTheDocument();
      });
    });

    it("shows generic error for unexpected failures", async () => {
      const user = userEvent.setup();
      server.use(http.put("*/admin/api/users/:id", () => HttpResponse.error()));
      renderModal();

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(screen.getByText(/failed to update user/i)).toBeInTheDocument();
      });
    });
  });

  describe("client-side validation", () => {
    it("allows submit with a blank password (password kept as-is)", async () => {
      const user = userEvent.setup();
      renderModal();
      await user.click(screen.getByRole("button", { name: /save changes/i }));
      await waitFor(() => expect(updateSpy).toHaveBeenCalled());
    });

    it("rejects a too-short password on edit when the user is changing it", async () => {
      const user = userEvent.setup();
      renderModal();
      const passwordInput = screen.getByLabelText(/^password$/i);
      await user.type(passwordInput, "abc");
      await user.click(screen.getByRole("button", { name: /save changes/i }));

      expect(updateSpy).not.toHaveBeenCalled();
      expect(passwordInput).toHaveAttribute("aria-invalid", "true");
    });

    it("blocks submit when an existing field is edited to an invalid value", async () => {
      const user = userEvent.setup();
      renderModal();
      const usernameInput = screen.getByLabelText(/^username$/i);
      await user.clear(usernameInput);
      await user.type(usernameInput, "Invalid Username!");

      await user.click(screen.getByRole("button", { name: /save changes/i }));
      expect(updateSpy).not.toHaveBeenCalled();
      expect(usernameInput).toHaveAttribute("aria-invalid", "true");
    });
  });

  describe("a user without a username", () => {
    it("saves an edit and keeps the username empty", async () => {
      const user = userEvent.setup();
      renderModal({ user: userWithoutUsername });

      const nameInput = screen.getByLabelText(/^name$/i);
      await user.clear(nameInput);
      await user.type(nameInput, "Alice Updated");
      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(updateSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({
              name: "Alice Updated",
              username: "",
            }),
          }),
        );
      });
    });

    it("does not mark the username input required", () => {
      renderModal({ user: userWithoutUsername });

      expect(screen.getByLabelText(/^username$/i)).not.toBeRequired();
    });

    it("sends a valid username typed in", async () => {
      const user = userEvent.setup();
      renderModal({ user: userWithoutUsername });

      await user.type(screen.getByLabelText(/^username$/i), "alice");
      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(updateSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({ username: "alice" }),
          }),
        );
      });
    });

    it("still rejects an invalid username typed in", async () => {
      const user = userEvent.setup();
      renderModal({ user: userWithoutUsername });
      const usernameInput = screen.getByLabelText(/^username$/i);

      await user.type(usernameInput, "Invalid Username!");
      await user.click(screen.getByRole("button", { name: /save changes/i }));

      expect(updateSpy).not.toHaveBeenCalled();
      expect(usernameInput).toHaveAttribute("aria-invalid", "true");
    });

    it("sends an empty username when only spaces are typed in", async () => {
      const user = userEvent.setup();
      renderModal({ user: userWithoutUsername });

      await user.type(screen.getByLabelText(/^username$/i), "   ");
      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(updateSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({ username: "" }),
          }),
        );
      });
    });

    it("names the user by email in the description", () => {
      renderModal({ user: userWithoutUsername });

      expect(screen.getByText("alice@example.com")).toBeInTheDocument();
    });
  });

  describe("state reset on reopen", () => {
    it("reloads user data when modal is closed then reopened", async () => {
      const user = userEvent.setup();
      const { rerender } = renderModal({ user: mockUser });

      const nameInput = screen.getByLabelText(/^name$/i);
      await user.clear(nameInput);
      await user.type(nameInput, "Changed Name");

      rerender(
        <EditUserModal open={false} onClose={vi.fn()} user={mockUser} />,
      );
      rerender(<EditUserModal open={true} onClose={vi.fn()} user={mockUser} />);

      expect(screen.getByLabelText(/^name$/i)).toHaveValue("Alice Smith");
    });

    it("clears any error when closed then reopened", async () => {
      const user = userEvent.setup();
      server.use(http.put("*/admin/api/users/:id", () => HttpResponse.error()));
      const { rerender } = renderModal({ user: mockUser });

      await user.click(screen.getByRole("button", { name: /save changes/i }));
      await waitFor(() => screen.getByRole("alert"));

      rerender(
        <EditUserModal open={false} onClose={vi.fn()} user={mockUser} />,
      );
      rerender(<EditUserModal open={true} onClose={vi.fn()} user={mockUser} />);

      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    });
  });

  describe("changing a password", () => {
    const notice = "Password changed. Sign in with your new password.";

    function renderAtUsersPage() {
      const onClose = vi.fn();
      renderWithSignInPage(
        <Route
          path="/admin/users"
          element={<EditUserModal open onClose={onClose} user={mockUser} />}
        />,
        "/admin/users",
      );
      return onClose;
    }

    async function submitPassword() {
      const user = userEvent.setup();
      await user.type(screen.getByLabelText(/^password$/i), "NewPassword123!");
      await user.click(screen.getByRole("button", { name: /save changes/i }));
    }

    beforeEach(() => {
      server.use(http.get("*/info", () => HttpResponse.json(mockInfo())));
    });

    it("signs an admin who changes their own password out, with a notice to sign in again", async () => {
      useAuthStore.setState({ userId: "u1" });
      const onClose = renderAtUsersPage();

      await submitPassword();

      expect(await screen.findByText(notice)).toBeInTheDocument();
      expect(onClose).not.toHaveBeenCalled();
    });

    it("keeps the admin on the page when they change another user's password", async () => {
      const onClose = renderAtUsersPage();

      await submitPassword();

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
      expect(screen.queryByText(notice)).not.toBeInTheDocument();
    });

    it("keeps an admin who saves their own account without a new password on the page", async () => {
      const user = userEvent.setup();
      useAuthStore.setState({ userId: "u1" });
      const onClose = renderAtUsersPage();

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
      expect(screen.queryByText(notice)).not.toBeInTheDocument();
    });

    it("keeps the admin signed in with the error when saving their own new password fails", async () => {
      useAuthStore.setState({ userId: "u1" });
      server.use(
        http.put("*/admin/api/users/:id", () =>
          HttpResponse.json({}, { status: 409 }),
        ),
      );
      const onClose = renderAtUsersPage();

      await submitPassword();

      expect(await screen.findByRole("alert")).toHaveTextContent(
        /already exists/i,
      );
      expect(screen.queryByText(notice)).not.toBeInTheDocument();
      expect(onClose).not.toHaveBeenCalled();
      expect(useAuthStore.getState().signOutHandedOver).toBe(false);
    });
  });
});
