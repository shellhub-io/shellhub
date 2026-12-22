import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { describe, it, expect, vi, beforeEach } from "vitest";
import type { PublicKeyResponse } from "@/client";
import { dropFile } from "@/tests/dropFile";
import { mockPublicKey, mockTag } from "@/tests/factories";
import { server, setTags } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { ED25519_PUBLIC_KEY } from "@/tests/sshKeyFixtures";
import { createTestWrapper } from "@/tests/wrapper";
import KeyModal from "../KeyModal";

const Wrapper = createTestWrapper();

function renderModal(
  props: Partial<{
    open: boolean;
    editKey: PublicKeyResponse | null;
    onClose: () => void;
  }> = {},
) {
  const merged = { open: true, editKey: null, onClose: vi.fn(), ...props };
  return render(
    <Wrapper>
      <KeyModal {...merged} />
    </Wrapper>,
  );
}

function getSubmitButton() {
  return screen.getByRole("button", { name: /create key|save changes/i });
}

async function fillName(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) {
  const input = screen.getByPlaceholderText(/name used to identify/i);
  await user.clear(input);
  if (name) await user.type(input, name);
}

async function fillKeyData(
  user: ReturnType<typeof userEvent.setup>,
  key: string,
) {
  await user.click(screen.getByRole("button", { name: "Text" }));
  const ta = screen.getByLabelText(/public key data/i);
  await user.clear(ta);
  if (key) await user.type(ta, key);
}

async function dropKeyFile(name: string) {
  dropFile(
    screen.getByText("Drop key file, paste, or browse"),
    name,
    ED25519_PUBLIC_KEY,
  );
  await screen.findByText("Key loaded");
}

const VALID_KEY = "ssh-rsa AAAAB3NzaC1yc2E test@host";

describe("KeyModal", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    seedAuthStore();
    server.use(
      http.post(
        "*/api/sshkeys/public-keys",
        () => new HttpResponse(null, { status: 204 }),
      ),
      http.put(
        "*/api/sshkeys/public-keys/:fingerprint",
        () => new HttpResponse(null, { status: 204 }),
      ),
    );
    setTags(["production", "linux", "staging"]);
  });

  describe("add mode UI", () => {
    it("submit is disabled when form is empty", () => {
      renderModal();
      expect(getSubmitButton()).toBeDisabled();
    });
  });

  describe("edit mode UI", () => {
    it("pre-fills the name field from editKey", () => {
      renderModal({ editKey: mockPublicKey({ name: "my-server-key" }) });
      expect(screen.getByPlaceholderText(/name used to identify/i)).toHaveValue(
        "my-server-key",
      );
    });

    it("key data textarea is disabled in edit mode", () => {
      renderModal({ editKey: mockPublicKey() });
      expect(screen.getByLabelText(/public key data/i)).toBeDisabled();
    });
  });

  describe("filter pre-population from editKey", () => {
    it("shows no hostname input when editKey filter is all (hostname '.*')", () => {
      renderModal({
        editKey: mockPublicKey({ filter: { hostname: ".*", tags: [] } }),
      });
      expect(
        screen.queryByPlaceholderText(/e\.g\. \.\*/i),
      ).not.toBeInTheDocument();
    });

    it("pre-populates hostname when editKey has a non-wildcard hostname", () => {
      renderModal({
        editKey: mockPublicKey({ filter: { hostname: "^prod-.*", tags: [] } }),
      });
      expect(screen.getByPlaceholderText(/e\.g\. \.\*/i)).toHaveValue(
        "^prod-.*",
      );
    });

    it("pre-populates tags when editKey has tags", () => {
      renderModal({
        editKey: mockPublicKey({
          filter: {
            tags: [mockTag({ name: "production" }), mockTag({ name: "linux" })],
          },
        }),
      });
      expect(screen.getByText("production")).toBeInTheDocument();
      expect(screen.getByText("linux")).toBeInTheDocument();
    });
  });

  describe("create happy-path — all devices", () => {
    it("calls onClose after successful create", async () => {
      const user = userEvent.setup();
      const onClose = vi.fn();
      renderModal({ onClose });

      await fillName(user, "test-key");
      await fillKeyData(user, VALID_KEY);
      await user.click(getSubmitButton());

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });
  });

  describe("create happy-path — hostname filter", () => {
    it("calls onClose when hostname filter is selected and submitted", async () => {
      const user = userEvent.setup();
      const onClose = vi.fn();
      renderModal({ onClose });

      await fillName(user, "test-key");
      await fillKeyData(user, VALID_KEY);
      await user.click(
        screen.getByRole("radio", { name: /filter by hostname/i }),
      );
      await user.type(screen.getByPlaceholderText(/e\.g\. \.\*/i), "^prod-.*");
      await user.click(getSubmitButton());

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });
  });

  describe("create happy-path — tags filter", () => {
    it("calls onClose when tags filter is selected and tag chosen", async () => {
      const user = userEvent.setup();
      const onClose = vi.fn();
      renderModal({ onClose });

      await fillName(user, "test-key");
      await fillKeyData(user, VALID_KEY);
      await user.click(screen.getByRole("radio", { name: /filter by tags/i }));

      const tagInput = screen.getByPlaceholderText("Search tags...");
      await user.click(tagInput);
      await user.click(
        await screen.findByRole("option", { name: "production" }),
      );

      await user.click(getSubmitButton());

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });
  });

  describe("409 error handling", () => {
    it("marks the key data field when the key already exists", async () => {
      const user = userEvent.setup();
      server.use(
        http.post("*/api/sshkeys/public-keys", () =>
          HttpResponse.json({}, { status: 409 }),
        ),
      );
      renderModal();

      await fillName(user, "test-key");
      await fillKeyData(user, VALID_KEY);
      await user.click(getSubmitButton());

      await waitFor(() =>
        expect(
          screen.getByLabelText(/public key data/i),
        ).toHaveAccessibleDescription(/this public key already exists/i),
      );
    });
  });

  describe("400 error handling", () => {
    it("points at the key and the patterns when the server refuses a new key", async () => {
      const user = userEvent.setup();
      server.use(
        http.post("*/api/sshkeys/public-keys", () =>
          HttpResponse.json({ message: "invalid entity" }, { status: 400 }),
        ),
      );
      renderModal();

      await fillName(user, "test-key");
      await fillKeyData(user, VALID_KEY);
      await user.click(getSubmitButton());

      expect(
        await screen.findByText(/the key or a pattern isn't valid/i),
      ).toBeInTheDocument();
    });

    it("names the patterns when the server refuses an edit", async () => {
      const user = userEvent.setup();
      server.use(
        http.put("*/api/sshkeys/public-keys/:fingerprint", () =>
          HttpResponse.json({ message: "invalid entity" }, { status: 400 }),
        ),
      );
      renderModal({ editKey: mockPublicKey() });

      await user.click(getSubmitButton());

      expect(
        await screen.findByText(/^a pattern isn't valid/i),
      ).toBeInTheDocument();
    });
  });

  describe("generic root error", () => {
    it("shows the error message in a root error paragraph", async () => {
      const user = userEvent.setup();
      server.use(
        http.post("*/api/sshkeys/public-keys", () =>
          HttpResponse.json({ message: "Server meltdown" }, { status: 500 }),
        ),
      );
      renderModal();

      await fillName(user, "test-key");
      await fillKeyData(user, VALID_KEY);
      await user.click(getSubmitButton());

      expect(
        await screen.findByText(/failed to create public key/i),
      ).toBeInTheDocument();
    });
  });

  describe("update happy-path", () => {
    it("calls onClose after successful update", async () => {
      const user = userEvent.setup();
      const onClose = vi.fn();
      renderModal({ editKey: mockPublicKey(), onClose });

      await user.click(getSubmitButton());

      await waitFor(() => expect(onClose).toHaveBeenCalledTimes(1));
    });
  });

  describe("reset on reopen", () => {
    it("clears fields when reopened in add mode after edit", () => {
      const { rerender } = renderModal({
        editKey: mockPublicKey({ name: "old" }),
      });

      rerender(
        <Wrapper>
          <KeyModal open={false} editKey={null} onClose={vi.fn()} />
        </Wrapper>,
      );
      rerender(
        <Wrapper>
          <KeyModal open editKey={null} onClose={vi.fn()} />
        </Wrapper>,
      );

      expect(screen.getByPlaceholderText(/name used to identify/i)).toHaveValue(
        "",
      );
    });

    it("updates pre-filled values when editKey changes on reopen", () => {
      const key1 = mockPublicKey({ name: "key-one" });
      const key2 = mockPublicKey({ name: "key-two" });
      const { rerender } = renderModal({ editKey: key1 });

      expect(screen.getByPlaceholderText(/name used to identify/i)).toHaveValue(
        "key-one",
      );

      rerender(
        <Wrapper>
          <KeyModal open={false} editKey={key2} onClose={vi.fn()} />
        </Wrapper>,
      );
      rerender(
        <Wrapper>
          <KeyModal open editKey={key2} onClose={vi.fn()} />
        </Wrapper>,
      );

      expect(screen.getByPlaceholderText(/name used to identify/i)).toHaveValue(
        "key-two",
      );
    });
  });

  describe("onFileName auto-fill", () => {
    it("auto-fills the name field when it is empty and a filename is provided", async () => {
      renderModal();

      await dropKeyFile("my-key-file.pub");

      expect(screen.getByPlaceholderText(/name used to identify/i)).toHaveValue(
        "my-key-file",
      );
    });

    it("does not overwrite a name already typed by the user", async () => {
      const user = userEvent.setup();
      renderModal();

      await fillName(user, "existing-name");
      await dropKeyFile("my-key-file.pub");

      expect(screen.getByPlaceholderText(/name used to identify/i)).toHaveValue(
        "existing-name",
      );
    });
  });

  describe("name length validation", () => {
    it("keeps submit disabled when name exceeds 64 characters", async () => {
      const user = userEvent.setup();
      renderModal();

      const longName = "a".repeat(65);
      await fillName(user, longName);
      await fillKeyData(user, VALID_KEY);

      await waitFor(() => expect(getSubmitButton()).toBeDisabled());
    });

    it("enables submit when name is exactly 64 characters", async () => {
      const user = userEvent.setup();
      renderModal();

      const exactName = "a".repeat(64);
      await fillName(user, exactName);
      await fillKeyData(user, VALID_KEY);

      await waitFor(() => expect(getSubmitButton()).not.toBeDisabled());
    });
  });
});
