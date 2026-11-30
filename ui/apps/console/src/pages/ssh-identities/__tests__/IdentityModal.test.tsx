import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import IdentityModal from "../IdentityModal";
import { useAuthStore } from "@/stores/authStore";

const { LONG_FILE_NAME } = vi.hoisted(() => ({
  LONG_FILE_NAME: "deploy-key-".repeat(7),
}));

vi.mock("@/utils/sshKeys", () => ({
  isPublicKeyValid: () => true,
}));

vi.mock("@/components/common/Modal", async () => ({
  default: (await import("@/tests/mocks")).MockModal,
}));

vi.mock("@/components/common/fields/KeyFileInput", () => ({
  default: ({
    label,
    value,
    onChange,
    onFileName,
  }: {
    label: string;
    value: string;
    onChange: (v: string) => void;
    onFileName: (name: string) => void;
  }) => (
    <>
      <textarea
        aria-label={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <button type="button" onClick={() => onFileName(LONG_FILE_NAME)}>
        import file
      </button>
    </>
  ),
}));

function renderModal() {
  return render(<IdentityModal open editIdentity={null} onClose={vi.fn()} />, {
    wrapper: createTestWrapper({ initialEntries: ["/"] }),
  });
}

const KEY = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILqk test@host";

async function submitNewKey() {
  const user = userEvent.setup();
  await user.type(screen.getByLabelText(/name/i), "laptop");
  await user.type(screen.getByLabelText(/public key data/i), KEY);
  await user.click(screen.getByRole("button", { name: /add key/i }));
}

let identityCalled: boolean;

beforeEach(() => {
  vi.clearAllMocks();
  identityCalled = false;
  useAuthStore.setState({ role: "owner" });
  server.use(
    http.post("*/api/ssh-identities", () => {
      identityCalled = true;
      return HttpResponse.json({});
    }),
    http.patch(
      "*/api/ssh-identities/:id",
      () => new HttpResponse(null, { status: 204 }),
    ),
  );
});

describe("IdentityModal", () => {
  it("enrolls the pasted key for the caller by default", async () => {
    renderModal();

    await submitNewKey();

    await waitFor(() => expect(identityCalled).toBe(true));
  });

  it("cuts an imported file's name to the server's name limit", async () => {
    const user = userEvent.setup();
    renderModal();

    await user.click(screen.getByRole("button", { name: /import file/i }));

    expect(screen.getByLabelText(/name/i)).toHaveValue(
      "deploy-key-deploy-key-deploy-key-deploy-key-deploy-key-deploy-ke",
    );
  });

  it("explains the SSH key limit", async () => {
    server.use(
      http.post("*/api/ssh-identities", () =>
        HttpResponse.json(
          { message: "ssh identity limit reached" },
          { status: 403 },
        ),
      ),
    );
    renderModal();

    await submitNewKey();

    expect(
      await screen.findByText(/SSH key limit is reached/i),
    ).toBeInTheDocument();
  });
});
