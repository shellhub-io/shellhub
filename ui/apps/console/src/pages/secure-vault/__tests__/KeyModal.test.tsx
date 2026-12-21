import { render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { useVaultStore } from "@/stores/vaultStore";
import {
  ED25519_ENCRYPTED_FINGERPRINT,
  ED25519_ENCRYPTED_KEY,
  ED25519_FINGERPRINT,
  ED25519_PRIVATE_KEY,
  ENCRYPTED_KEY_PASSPHRASE,
  RSA_FINGERPRINT,
  RSA_PRIVATE_KEY,
} from "@/tests/sshKeyFixtures";
import { openVault } from "@/tests/vault";
import type { VaultKeyEntry } from "@/types/vault";
import KeyModal from "../KeyModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

vi.mock("@/components/common/fields/KeyFileInput", () => ({
  default: ({
    label,
    id,
    value,
    onChange,
    disabled,
    error,
  }: {
    label: string;
    id: string;
    value: string;
    onChange: (v: string) => void;
    disabled?: boolean;
    error?: string | null;
  }) => (
    <div>
      <label htmlFor={id}>{label}</label>
      <textarea
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={disabled}
        aria-invalid={!!error}
      />
      {error && <p role="alert">{error}</p>}
    </div>
  ),
}));

const storedEntry: VaultKeyEntry = {
  id: "key-1",
  name: "Production Server",
  data: RSA_PRIVATE_KEY,
  hasPassphrase: false,
  fingerprint: RSA_FINGERPRINT,
  algorithm: "RSA 2048",
  createdAt: "2024-01-01T00:00:00Z",
  updatedAt: "2024-01-01T00:00:00Z",
};

beforeEach(() => {
  useAuthStore.setState({ user: "testuser", tenant: "test-tenant" });
  useVaultStore.setState(useVaultStore.getInitialState(), true);
});

function renderModal(
  overrides: Partial<{
    open: boolean;
    editKey: VaultKeyEntry | null;
    onClose: () => void;
  }> = {},
) {
  const defaults = { open: true, editKey: null, onClose: vi.fn() };
  const props = { ...defaults, ...overrides };
  return { onClose: props.onClose, ...render(<KeyModal {...props} />) };
}

async function fillName(user: UserEvent, name: string) {
  await user.type(screen.getByLabelText(/^name$/i), name);
}

async function fillKey(user: UserEvent, pem: string) {
  await user.click(screen.getByLabelText(/^private key$/i));
  await user.paste(pem);
}

async function submitNewKey(user: UserEvent, pem: string, name = "My Key") {
  await fillKey(user, pem);
  await fillName(user, name);
  await user.click(screen.getByRole("button", { name: /add key/i }));
}

describe("KeyModal", () => {
  describe("rendering — add mode", () => {
    it("submit button is disabled when form is empty", () => {
      renderModal();
      expect(screen.getByRole("button", { name: /add key/i })).toBeDisabled();
    });
  });

  describe("rendering — edit mode", () => {
    it("pre-fills the name field with the entry name", () => {
      renderModal({ editKey: storedEntry });
      expect(screen.getByLabelText(/^name$/i)).toHaveValue("Production Server");
    });

    it("key field is disabled in edit mode", () => {
      renderModal({ editKey: storedEntry });
      expect(screen.getByLabelText(/^private key$/i)).toBeDisabled();
    });
  });

  describe("form state reset on open", () => {
    it("clears fields when closed then reopened without editKey", () => {
      const { rerender } = renderModal({ editKey: storedEntry });

      rerender(<KeyModal open={false} editKey={null} onClose={vi.fn()} />);
      rerender(<KeyModal open editKey={null} onClose={vi.fn()} />);

      expect(screen.getByLabelText(/^name$/i)).toHaveValue("");
    });
  });

  describe("name field validation", () => {
    it("enables submit when both name and key are valid", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillKey(user, ED25519_PRIVATE_KEY);
      await fillName(user, "My Key");

      expect(
        screen.getByRole("button", { name: /add key/i }),
      ).not.toBeDisabled();
    });

    it("clears name error when the user starts typing again", async () => {
      const user = userEvent.setup();
      await openVault([{ ...storedEntry, name: "My Key" }]);
      renderModal();

      await submitNewKey(user, ED25519_PRIVATE_KEY);

      expect(await screen.findByText(/name is already used/i)).toBeVisible();

      await user.type(screen.getByLabelText(/^name$/i), "X");
      expect(
        screen.queryByText(/name is already used/i),
      ).not.toBeInTheDocument();
    });
  });

  describe("key validation", () => {
    it("shows key error when key is invalid", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillKey(user, "not-a-key");

      expect(
        screen.getByText(/invalid private key format/i),
      ).toBeInTheDocument();
    });

    it("shows passphrase field when key is encrypted", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillKey(user, ED25519_ENCRYPTED_KEY);

      expect(screen.getByLabelText(/passphrase/i)).toBeInTheDocument();
    });

    it("requires passphrase to be filled before enabling submit", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillKey(user, ED25519_ENCRYPTED_KEY);
      await fillName(user, "My Key");

      expect(screen.getByRole("button", { name: /add key/i })).toBeDisabled();
    });

    it("enables submit after providing passphrase for encrypted key", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillKey(user, ED25519_ENCRYPTED_KEY);
      await fillName(user, "My Key");
      await user.type(screen.getByLabelText(/passphrase/i), "secret");

      expect(
        screen.getByRole("button", { name: /add key/i }),
      ).not.toBeDisabled();
    });
  });

  describe("add flow", () => {
    it("stores the key with its fingerprint and algorithm, then closes", async () => {
      const user = userEvent.setup();
      await openVault();
      const { onClose } = renderModal();

      await submitNewKey(user, ED25519_PRIVATE_KEY);

      await waitFor(() => {
        expect(onClose).toHaveBeenCalledTimes(1);
      });
      expect(useVaultStore.getState().keys).toEqual([
        expect.objectContaining({
          name: "My Key",
          data: ED25519_PRIVATE_KEY,
          hasPassphrase: false,
          fingerprint: ED25519_FINGERPRINT,
          algorithm: "Ed25519",
        }),
      ]);
    });

    it("stores an encrypted key with the fingerprint its passphrase unlocks", async () => {
      const user = userEvent.setup();
      await openVault();
      const { onClose } = renderModal();

      await fillKey(user, ED25519_ENCRYPTED_KEY);
      await fillName(user, "My Key");
      await user.type(
        screen.getByLabelText(/passphrase/i),
        ENCRYPTED_KEY_PASSPHRASE,
      );
      await user.click(screen.getByRole("button", { name: /add key/i }));

      await waitFor(() => {
        expect(onClose).toHaveBeenCalledTimes(1);
      });
      expect(useVaultStore.getState().keys).toEqual([
        expect.objectContaining({
          fingerprint: ED25519_ENCRYPTED_FINGERPRINT,
          hasPassphrase: true,
        }),
      ]);
    });
  });

  describe("edit flow", () => {
    it("renames the entry and closes on submit", async () => {
      const user = userEvent.setup();
      await openVault([storedEntry]);
      const { onClose } = renderModal({ editKey: storedEntry });

      const nameInput = screen.getByLabelText(/^name$/i);
      await user.clear(nameInput);
      await user.type(nameInput, "Updated Name");

      await user.click(screen.getByRole("button", { name: /save changes/i }));

      await waitFor(() => {
        expect(onClose).toHaveBeenCalledTimes(1);
      });
      expect(useVaultStore.getState().keys).toEqual([
        expect.objectContaining({ id: "key-1", name: "Updated Name" }),
      ]);
    });
  });

  describe("error states — duplicate key", () => {
    const NAME_TAKEN = /name is already used/i;
    const KEY_TAKEN = /private key is already stored/i;

    const sameKey = {
      data: ED25519_PRIVATE_KEY,
      fingerprint: ED25519_FINGERPRINT,
    };
    const otherKey = {
      data: storedEntry.data,
      fingerprint: storedEntry.fingerprint,
    };

    it.each([
      ["name", "My Key", otherKey, [NAME_TAKEN], [KEY_TAKEN]],
      ["private_key", "Other Key", sameKey, [KEY_TAKEN], [NAME_TAKEN]],
      ["both", "My Key", sameKey, [NAME_TAKEN, KEY_TAKEN], []],
    ] as const)(
      "a stored key that matches on %s marks only the matching field",
      async (_field, storedName, storedKey, messages, absent) => {
        const user = userEvent.setup();
        await openVault([{ ...storedEntry, ...storedKey, name: storedName }]);
        renderModal();

        await submitNewKey(user, ED25519_PRIVATE_KEY);

        await waitFor(() => {
          messages.forEach((message) => {
            expect(screen.getByText(message)).toBeInTheDocument();
          });
        });
        absent.forEach((message) => {
          expect(screen.queryByText(message)).not.toBeInTheDocument();
        });
      },
    );
  });

  describe("error states — vault not open", () => {
    it("reports that the vault is locked when adding a key", async () => {
      const user = userEvent.setup();
      renderModal();

      await submitNewKey(user, ED25519_PRIVATE_KEY);

      expect(await screen.findByText("Vault is locked")).toBeInTheDocument();
    });
  });

  describe("error states — unreadable key", () => {
    it("reports a wrong passphrase on an encrypted key", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillKey(user, ED25519_ENCRYPTED_KEY);
      await fillName(user, "My Key");
      await user.type(screen.getByLabelText(/passphrase/i), "wrongpass");
      await user.click(screen.getByRole("button", { name: /add key/i }));

      expect(
        await screen.findByText(/incorrect passphrase/i),
      ).toBeInTheDocument();
    });
  });

  describe("cancel", () => {
    it("calls onClose when Cancel is clicked", async () => {
      const user = userEvent.setup();
      const { onClose } = renderModal();

      await user.click(screen.getByRole("button", { name: /cancel/i }));
      expect(onClose).toHaveBeenCalledTimes(1);
    });
  });
});
