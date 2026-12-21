import { render, screen } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { describe, it, expect, vi } from "vitest";
import { getFingerprint, validatePrivateKey } from "@/utils/sshKeys";
import KeyModal from "../KeyModal";

// eslint-disable-next-line conventions/no-own-module-mock -- no real key fails getFingerprint with an error other than KeyParseError, or validates as plain and then fails to parse
vi.mock("@/utils/sshKeys", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/utils/sshKeys")>()),
  validatePrivateKey: vi.fn(),
  getFingerprint: vi.fn(),
}));

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

function throwOnRead(encrypted: boolean) {
  vi.mocked(validatePrivateKey).mockReturnValue({ valid: true, encrypted });
  vi.mocked(getFingerprint).mockImplementation(() => {
    throw new Error("Unreadable");
  });
}

async function enterKey(user: UserEvent) {
  render(<KeyModal open editKey={null} onClose={vi.fn()} />);
  await user.click(
    screen.getByRole("button", { name: /drop private key file/i }),
  );
  await user.paste("-----BEGIN OPENSSH PRIVATE KEY-----");
  await user.type(screen.getByLabelText(/^name$/i), "My Key");
}

describe("KeyModal on a key that validates but cannot be read", () => {
  it("reports that an encrypted key could not be decrypted", async () => {
    const user = userEvent.setup();
    throwOnRead(true);
    await enterKey(user);
    await user.type(screen.getByLabelText(/passphrase/i), "secret");
    await user.click(screen.getByRole("button", { name: /add key/i }));

    expect(
      await screen.findByText(/could not decrypt key/i),
    ).toBeInTheDocument();
  });

  it("reports that a plain key could not be read", async () => {
    const user = userEvent.setup();
    throwOnRead(false);
    await enterKey(user);
    await user.click(screen.getByRole("button", { name: /add key/i }));

    expect(
      await screen.findByText(/failed to read private key/i),
    ).toBeInTheDocument();
  });
});
