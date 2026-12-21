import { render, screen, act, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import React from "react";
import { describe, it, expect, vi, beforeEach, onTestFinished } from "vitest";
import ConnectModal from "@/components/ConnectModal";
import { useVaultStore } from "@/stores/vaultStore";
import { mockDevice, mockLegacyNamespace } from "@/tests/factories";
import { connectDialogHandlers } from "@/tests/handlers";
import { server } from "@/tests/msw";
import { seedAuthStore, VALID_JWT } from "@/tests/seedAuthStore";
import { RSA_PRIVATE_KEY } from "@/tests/sshKeyFixtures";
import { openVault } from "@/tests/vault";
import { createTestWrapper } from "@/tests/wrapper";
import { DEFAULT_VAULT_SETTINGS, type VaultKeyEntry } from "@/types/vault";
import SecureVault from "../index";

vi.mock("@/components/common/PageHeader", () => ({
  default: ({
    title,
    children,
  }: {
    title: string;
    children?: React.ReactNode;
  }) => (
    <div>
      <h1>{title}</h1>
      {children}
    </div>
  ),
}));

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

vi.mock("@/components/vault/VaultLockedBanner", () => ({
  default: ({ onUnlock }: { onUnlock: () => void }) => (
    <div>
      <button type="button" onClick={onUnlock}>
        Unlock Vault
      </button>
    </div>
  ),
}));

vi.mock("@/components/common/CopyButton", async () => ({
  default: (await import("@/tests/mocks")).MockCopyButton,
}));

vi.mock("@/components/common/fields/InputField", () => ({
  default: ({
    id,
    label,
    value,
    onChange,
    placeholder,
  }: {
    id: string;
    label: string;
    value: string;
    onChange: (v: string) => void;
    placeholder?: string;
    autoFocus?: boolean;
  }) => (
    <div>
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
      />
    </div>
  ),
}));

vi.mock("@/components/common/fields/PasswordField", () => ({
  default: ({
    id,
    label,
    value,
    onChange,
    placeholder,
  }: {
    id: string;
    label: string;
    value: string;
    onChange: (v: string) => void;
    placeholder?: string;
    autoComplete?: string;
    suppressPasswordManager?: boolean;
    hint?: string;
  }) => (
    <div>
      <label htmlFor={id}>{label}</label>
      <input
        id={id}
        type="password"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder={placeholder}
      />
    </div>
  ),
}));

vi.mock("@/components/common/fields/FieldLabel", () => ({
  default: ({
    children,
    htmlFor,
  }: {
    children: React.ReactNode;
    htmlFor?: string;
  }) => <label htmlFor={htmlFor}>{children}</label>,
}));

vi.mock("@/components/common/fields/RadioCard", () => ({
  default: ({
    label,
  }: {
    value: string;
    label: string;
    icon?: React.ReactNode;
    description?: string;
  }) => <div>{label}</div>,
}));

vi.mock("@/components/common/fields/RadioSegment", () => ({
  default: ({
    value,
    label,
  }: {
    value: string;
    label: string;
    icon?: React.ReactNode;
  }) => (
    <label>
      <input type="radio" value={value} />
      {label}
    </label>
  ),
}));

vi.mock("@/components/common/fields/RadioGroupField", () => ({
  default: ({
    label,
    value,
    onChange,
    children,
    containerClassName,
  }: {
    label: string;
    value: string;
    onChange: (v: string) => void;
    children: React.ReactNode;
    containerClassName?: string;
  }) => (
    <div>
      <span>{label}</span>
      <div className={containerClassName}>{children}</div>
      <select
        aria-label={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        <option value="password">Password</option>
        <option value="key">Private Key</option>
        <option value="vault">Vault</option>
        <option value="manual">Manual</option>
      </select>
    </div>
  ),
}));

vi.mock("@/components/vault/VaultSetupDialog", () => ({
  default: ({ open, onClose }: { open: boolean; onClose: () => void }) =>
    open ? (
      <dialog open aria-label="Setup Vault">
        <button type="button" onClick={onClose}>
          Close Setup
        </button>
      </dialog>
    ) : null,
}));

vi.mock("@/components/vault/VaultUnlockDialog", () => ({
  default: ({ open, onClose }: { open: boolean; onClose: () => void }) =>
    open ? (
      <dialog open aria-label="Unlock Vault">
        <button type="button" onClick={onClose}>
          Close Unlock
        </button>
      </dialog>
    ) : null,
}));

vi.mock("@/components/vault/VaultSettingsSection", () => ({
  default: () => <div />,
}));

vi.mock("../KeyModal", () => ({
  default: ({
    open,
    editKey,
    onClose,
  }: {
    open: boolean;
    editKey: VaultKeyEntry | null;
    onClose: () => void;
  }) =>
    open ? (
      <dialog
        open
        aria-label={editKey ? "Edit Private Key" : "Add Private Key"}
      >
        <button type="button" onClick={onClose}>
          Close Modal
        </button>
      </dialog>
    ) : null,
}));

vi.mock("../KeyDeleteDialog", () => ({
  default: ({
    open,
    entry,
    onClose,
  }: {
    open: boolean;
    entry: VaultKeyEntry | null;
    onClose: () => void;
  }) =>
    open ? (
      <dialog open aria-label="Delete Key Dialog">
        {entry && <span>{entry.name}</span>}
        <button type="button" onClick={onClose}>
          Close Delete
        </button>
      </dialog>
    ) : null,
}));

const makeKey = (overrides: Partial<VaultKeyEntry> = {}): VaultKeyEntry => ({
  id: "key-1",
  name: "Production Server",
  data: RSA_PRIVATE_KEY,
  hasPassphrase: false,
  fingerprint: "aa:bb:cc:dd",
  createdAt: "2024-01-01T00:00:00Z",
  updatedAt: "2024-01-01T00:00:00Z",
  ...overrides,
});

async function openLockedVault() {
  await openVault();
  useVaultStore.getState().lock();
}

beforeEach(() => {
  seedAuthStore();
  useVaultStore.setState(useVaultStore.getInitialState(), true);
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(mockLegacyNamespace()),
    ),
    http.get("*/api/auth/token/:tenant", () =>
      HttpResponse.json({ token: VALID_JWT, role: "owner" }),
    ),
    http.post(
      "*/api/ssh-identities",
      () => new HttpResponse(null, { status: 204 }),
    ),
  );
});

function renderSecureVault() {
  return render(<SecureVault />, { wrapper: createTestWrapper() });
}

describe("SecureVault", () => {
  describe("uninitialized state", () => {
    it("reads the stored vault on mount", async () => {
      await openLockedVault();
      useVaultStore.setState({ status: "uninitialized" });
      renderSecureVault();
      expect(
        await screen.findByRole("heading", { name: /your vault is locked/i }),
      ).toBeInTheDocument();
    });
  });

  describe("locked state", () => {
    it("does not render the keys table", async () => {
      await openLockedVault();
      renderSecureVault();
      expect(
        await screen.findByRole("heading", { name: /your vault is locked/i }),
      ).toBeInTheDocument();
      expect(screen.queryByRole("table")).not.toBeInTheDocument();
    });
  });

  describe("unlocked state — with keys", () => {
    const keys = [
      makeKey({
        id: "key-1",
        name: "Production Server",
        fingerprint: "aa:bb:cc:dd",
      }),
      makeKey({
        id: "key-2",
        name: "Staging Server",
        fingerprint: "11:22:33:44",
        hasPassphrase: true,
      }),
    ];

    it("shows lock icon for keys with passphrase", async () => {
      await openVault(keys);
      renderSecureVault();
      expect(screen.getByTitle("Encrypted")).toBeInTheDocument();
    });

    it("does not show lock icon for keys without passphrase", async () => {
      await openVault([
        makeKey({
          id: "key-1",
          name: "Production Server",
          fingerprint: "aa:bb:cc:dd",
          hasPassphrase: false,
        }),
      ]);
      renderSecureVault();
      expect(screen.queryByTitle("Encrypted")).not.toBeInTheDocument();
    });

    it("opens the Delete dialog with the correct entry when Delete is clicked", async () => {
      const user = userEvent.setup();
      await openVault(keys);
      renderSecureVault();

      const deleteButtons = screen.getAllByTitle(/delete/i);
      await user.click(deleteButtons[0]);

      const dialog = screen.getByRole("dialog", { name: /delete key dialog/i });
      expect(dialog).toBeInTheDocument();
      expect(dialog).toHaveTextContent("Production Server");
    });
  });

  describe("search filtering", () => {
    const keys = [
      makeKey({
        id: "key-1",
        name: "Production Server",
        fingerprint: "aa:bb:cc:dd",
      }),
      makeKey({
        id: "key-2",
        name: "Staging Server",
        fingerprint: "11:22:33:44",
      }),
    ];

    it("filters rows by name", async () => {
      const user = userEvent.setup();
      await openVault(keys);
      renderSecureVault();

      await user.type(
        screen.getByPlaceholderText(/search by name or fingerprint/i),
        "Production",
      );

      expect(screen.getByText("Production Server")).toBeInTheDocument();
      expect(screen.queryByText("Staging Server")).not.toBeInTheDocument();
    });

    it("filters rows by fingerprint", async () => {
      const user = userEvent.setup();
      await openVault(keys);
      renderSecureVault();

      await user.type(
        screen.getByPlaceholderText(/search by name or fingerprint/i),
        "11:22",
      );

      expect(screen.queryByText("Production Server")).not.toBeInTheDocument();
      expect(screen.getByText("Staging Server")).toBeInTheDocument();
    });

    it("shows no-match message when search yields no results", async () => {
      const user = userEvent.setup();
      await openVault(keys);
      renderSecureVault();

      await user.type(
        screen.getByPlaceholderText(/search by name or fingerprint/i),
        "nonexistent",
      );

      expect(screen.getByText(/no keys matching/i)).toBeInTheDocument();
    });

    it("search is case-insensitive", async () => {
      const user = userEvent.setup();
      await openVault(keys);
      renderSecureVault();

      await user.type(
        screen.getByPlaceholderText(/search by name or fingerprint/i),
        "production",
      );

      expect(screen.getByText("Production Server")).toBeInTheDocument();
    });
  });

  describe("auto-lock nonce — auto-open unlock dialog", () => {
    async function openVaultThatIdles() {
      vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
      onTestFinished(() => {
        vi.useRealTimers();
      });
      await openVault();
    }

    function idleOut() {
      vi.advanceTimersByTime(
        DEFAULT_VAULT_SETTINGS.autoLockTimeoutMinutes * 60_000,
      );
    }

    it("opens VaultUnlockDialog when the vault locks on idle while mounted", async () => {
      await openVaultThatIdles();
      renderSecureVault();
      expect(
        screen.getByPlaceholderText(/search by name or fingerprint/i),
      ).toBeInTheDocument();

      act(idleOut);

      expect(
        screen.getByRole("dialog", { name: /unlock vault/i }),
      ).toBeInTheDocument();
    });

    it("does NOT auto-open unlock dialog on manual lock (nonce unchanged)", async () => {
      await openVault();
      renderSecureVault();
      await screen.findByPlaceholderText(/search by name or fingerprint/i);

      act(() => {
        useVaultStore.getState().lock();
      });

      expect(
        screen.getByRole("heading", { name: /your vault is locked/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("dialog", { name: /unlock vault/i }),
      ).not.toBeInTheDocument();
    });

    it("does NOT auto-open unlock dialog for a stale nonce after remount", async () => {
      await openLockedVault();
      useVaultStore.setState({ autoLockNonce: 1 });
      renderSecureVault();

      expect(
        await screen.findByRole("heading", { name: /your vault is locked/i }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("dialog", { name: /unlock vault/i }),
      ).not.toBeInTheDocument();
    });

    it("hook count is stable across unlocked→locked transition (no hook-order crash)", async () => {
      await openVaultThatIdles();
      const { rerender } = renderSecureVault();
      expect(
        screen.getByPlaceholderText(/search by name or fingerprint/i),
      ).toBeInTheDocument();

      act(idleOut);

      expect(() => rerender(<SecureVault />)).not.toThrow();
    });
  });

  describe("ConnectModal — auto-lock degrade", () => {
    const vaultKey = makeKey({
      id: "vault-key-1",
      name: "My Key",
      fingerprint: "ff:ee:dd:cc",
    });

    beforeEach(() => {
      server.use(
        http.get("*/api/devices/:uid", () =>
          HttpResponse.json(mockDevice({ uid: "dev-1", name: "my-device" })),
        ),
        ...connectDialogHandlers,
      );
    });

    function renderConnectModal() {
      return render(
        <ConnectModal
          open
          onClose={vi.fn()}
          deviceUid="dev-1"
          deviceName="my-device"
          sshid="my-device.ns@localhost"
        />,
        { wrapper: createTestWrapper() },
      );
    }

    async function chooseKeyAuth(user: ReturnType<typeof userEvent.setup>) {
      await user.selectOptions(
        await screen.findByRole("combobox", { name: "Authentication" }),
        "key",
      );
    }

    it("disables opening the shell when vault auto-locks while modal is open", async () => {
      const user = userEvent.setup();
      await openVault([vaultKey]);
      const { rerender } = renderConnectModal();
      await chooseKeyAuth(user);
      await user.selectOptions(
        screen.getByRole("combobox", { name: "Key" }),
        "vault-key-1",
      );
      expect(
        screen.getByRole("button", { name: "Open in browser" }),
      ).toBeEnabled();

      act(() => {
        useVaultStore.getState().lock();
      });
      rerender(
        <ConnectModal
          open
          onClose={vi.fn()}
          deviceUid="dev-1"
          deviceName="my-device"
          sshid="my-device.ns@localhost"
        />,
      );

      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: "Open in browser" }),
        ).toBeDisabled(),
      );
    });

    it("hides key-selection UI when vault is locked", async () => {
      const user = userEvent.setup();
      await openVault([vaultKey]);
      const { rerender } = renderConnectModal();
      await chooseKeyAuth(user);
      expect(screen.getByRole("radio", { name: "Vault" })).toBeInTheDocument();

      act(() => {
        useVaultStore.getState().lock();
      });
      rerender(
        <ConnectModal
          open
          onClose={vi.fn()}
          deviceUid="dev-1"
          deviceName="my-device"
          sshid="my-device.ns@localhost"
        />,
      );

      expect(
        screen.queryByRole("radio", { name: "Vault" }),
      ).not.toBeInTheDocument();
      expect(
        screen.queryByRole("radio", { name: "Manual" }),
      ).not.toBeInTheDocument();
    });

    it("does not crash when vault auto-locks while key auth mode is active", async () => {
      const user = userEvent.setup();
      await openVault([vaultKey]);
      const { rerender } = renderConnectModal();
      await chooseKeyAuth(user);

      act(() => {
        useVaultStore.getState().lock();
      });

      expect(() =>
        rerender(
          <ConnectModal
            open
            onClose={vi.fn()}
            deviceUid="dev-1"
            deviceName="my-device"
            sshid="my-device.ns@localhost"
          />,
        ),
      ).not.toThrow();
    });
  });
});
