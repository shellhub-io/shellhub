import { describe, it, expect, vi, beforeEach } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useVaultStore } from "@/stores/vaultStore";
import { DSA_ENCRYPTED_KEY, DSA_PRIVATE_KEY } from "@/tests/sshKeyFixtures";
import KeyModal from "../KeyModal";

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

const UNSUPPORTED_DSA =
  "DSA keys are not supported. Use an RSA, ECDSA or Ed25519 key.";

function dropKeyFile(pem: string) {
  fireEvent.drop(screen.getByText("Drop private key file, paste, or browse"), {
    dataTransfer: {
      files: [new File([pem], "id_dsa", { type: "text/plain" })],
    },
  });
}

describe("KeyModal with real keys", () => {
  beforeEach(() => {
    useVaultStore.setState(useVaultStore.getInitialState(), true);
  });

  it("loads a dropped key file of an unsupported type and names the type", async () => {
    render(<KeyModal open editKey={null} onClose={vi.fn()} />);

    dropKeyFile(DSA_PRIVATE_KEY);

    expect(await screen.findByText(UNSUPPORTED_DSA)).toBeInTheDocument();
  });

  it("refuses an encrypted key whose passphrase reveals an unsupported type", async () => {
    const user = userEvent.setup();
    const addKey = vi.fn();
    useVaultStore.setState({ addKey });
    render(<KeyModal open editKey={null} onClose={vi.fn()} />);

    dropKeyFile(DSA_ENCRYPTED_KEY);
    await user.type(await screen.findByLabelText(/passphrase/i), "secret123");
    await user.type(screen.getByLabelText(/^name$/i), "My Key");
    await user.click(screen.getByRole("button", { name: /add key/i }));

    expect(await screen.findByText(UNSUPPORTED_DSA)).toBeInTheDocument();
    expect(addKey).not.toHaveBeenCalled();
  });
});
