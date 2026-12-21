import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { useVaultStore } from "@/stores/vaultStore";
import { openVault } from "@/tests/vault";
import type { VaultKeyEntry } from "@/types/vault";
import KeyDeleteDialog from "../KeyDeleteDialog";

vi.mock("@/components/common/ConfirmDialog", async () => ({
  default: (await import("@/tests/mocks")).MockConfirmDialog,
}));

const entry: VaultKeyEntry = {
  id: "key-1",
  name: "Production Server",
  data: "-----BEGIN OPENSSH PRIVATE KEY-----\ntest\n-----END OPENSSH PRIVATE KEY-----",
  hasPassphrase: false,
  fingerprint: "aa:bb:cc:dd",
  createdAt: "2024-01-01T00:00:00Z",
  updatedAt: "2024-01-01T00:00:00Z",
};
beforeEach(() => {
  useAuthStore.setState({ user: "testuser", tenant: "test-tenant" });
  useVaultStore.setState(useVaultStore.getInitialState(), true);
});

describe("KeyDeleteDialog", () => {
  describe("rendering", () => {
    it("renders nothing when open is false", () => {
      render(<KeyDeleteDialog open={false} entry={entry} onClose={vi.fn()} />);
      expect(screen.queryByText("Delete private key")).not.toBeInTheDocument();
    });

    it("renders dialog with title and entry name when open", () => {
      render(<KeyDeleteDialog open entry={entry} onClose={vi.fn()} />);
      expect(screen.getByText("Delete private key")).toBeInTheDocument();
      expect(screen.getByText("Production Server")).toBeInTheDocument();
    });

    it("renders nothing when entry is null", () => {
      render(<KeyDeleteDialog open entry={null} onClose={vi.fn()} />);
      expect(screen.queryByText("Production Server")).not.toBeInTheDocument();
    });
  });

  describe("cancel", () => {
    it("closes without deleting when Cancel is clicked", async () => {
      const user = userEvent.setup();
      await openVault([entry]);
      const onClose = vi.fn();
      render(<KeyDeleteDialog open entry={entry} onClose={onClose} />);

      await user.click(screen.getByRole("button", { name: /cancel/i }));
      expect(onClose).toHaveBeenCalledTimes(1);
      expect(useVaultStore.getState().keys).toEqual([entry]);
    });
  });

  describe("confirm delete", () => {
    it("removes the entry by id and closes when Delete is confirmed", async () => {
      const user = userEvent.setup();
      await openVault([entry]);
      const onClose = vi.fn();
      render(<KeyDeleteDialog open entry={entry} onClose={onClose} />);

      await user.click(screen.getByRole("button", { name: /delete/i }));

      await waitFor(() => {
        expect(onClose).toHaveBeenCalledTimes(1);
      });
      expect(useVaultStore.getState().keys).toEqual([]);
    });

    it("shows the store's error when the vault locks while the dialog is open", async () => {
      const user = userEvent.setup();
      await openVault([entry]);
      const onClose = vi.fn();
      render(<KeyDeleteDialog open entry={entry} onClose={onClose} />);

      act(() => {
        useVaultStore.getState().lock();
      });
      await user.click(screen.getByRole("button", { name: /delete/i }));

      expect(await screen.findByText("Key not found")).toBeInTheDocument();
      expect(onClose).not.toHaveBeenCalled();
    });
  });
});
