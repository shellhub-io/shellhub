import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
vi.unmock("@/hooks/useFocusTrap");
import { render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import type { ComponentProps } from "react";
import ConnectModal from "@/components/ConnectModal";
import { useInterfaceStore } from "@/stores/interfaceStore";
import { useLastLoginStore } from "@/stores/lastLoginStore";
import { setEdition } from "@/tests/edition";
import { mockDevice, mockNamespace } from "@/tests/factories";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { DSA_ENCRYPTED_KEY, DSA_PRIVATE_KEY } from "@/tests/sshKeyFixtures";
import { createTestWrapper } from "@/tests/wrapper";

// eslint-disable-next-line conventions/no-own-module-mock -- jsdom has no Origin Private File System, the recordings store
vi.mock("@/utils/recordings", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/utils/recordings")>()),
  isRecordingSupported: () => true,
}));

function serveConnectApi(legacy: boolean, sessionRecord = false) {
  server.use(
    http.get("*/api/namespaces/:tenant", () =>
      HttpResponse.json(
        mockNamespace({
          settings: {
            session_record: sessionRecord,
            connection_announcement: "",
            legacy,
            require_verified_device_key: false,
          },
        }),
      ),
    ),
    http.get("*/api/devices/:uid", () =>
      HttpResponse.json(mockDevice({ uid: "dev-1", name: "rustagent" })),
    ),
    http.get("*/api/ssh-identities", () => HttpResponse.json([])),
  );
}

function renderModal(sshid = "dev.rustagent@localhost") {
  return render(
    <ConnectModal
      open
      onClose={vi.fn()}
      deviceUid="dev-1"
      deviceName="rustagent"
      sshid={sshid}
    />,
    { wrapper: createTestWrapper() },
  );
}

const externalLink = () =>
  screen.queryByRole("link", { name: /open in external terminal/i });

async function pasteManualKey(user: UserEvent, pem: string) {
  await user.click(await screen.findByRole("radio", { name: "Private key" }));
  await user.click(screen.getByRole("textbox", { name: "Private key" }));
  await user.paste(pem);
}

async function submitManualKey(
  user: UserEvent,
  pem: string,
  passphrase: string,
) {
  await pasteManualKey(user, pem);
  await user.type(screen.getByLabelText("Passphrase"), passphrase);
  await user.click(screen.getByRole("button", { name: "Open in browser" }));
}

const recSwitch = () =>
  screen.findByRole("switch", { name: /record this session in this browser/i });

describe("ConnectModal", () => {
  beforeEach(() => {
    setEdition("community");
    seedAuthStore({ name: "gustavo", email: "gustavo@shellhub.io" });
    serveConnectApi(true);
  });

  it("opens with focus on the login field", async () => {
    renderModal();

    await waitFor(() => expect(screen.getByLabelText("Login")).toHaveFocus());
  });

  describe("external terminal", () => {
    it("links the SSHID as root while the login is empty", () => {
      renderModal();

      expect(externalLink()).toHaveAttribute(
        "href",
        "ssh://root%40dev.rustagent@localhost",
      );
    });

    it("links the SSHID as the login typed", async () => {
      const user = userEvent.setup();
      renderModal();

      await user.type(screen.getByLabelText("Login"), "deploy");

      expect(externalLink()).toHaveAttribute(
        "href",
        "ssh://deploy%40dev.rustagent@localhost",
      );
    });

    it("offers no link before the SSHID is known", () => {
      renderModal("3f1c9a0e7b2d");

      expect(externalLink()).not.toBeInTheDocument();
    });
  });

  describe("recording", () => {
    it("records in this browser by default", async () => {
      renderModal();

      expect(await recSwitch()).toHaveAttribute("aria-checked", "true");
    });

    it("stops recording in this browser when REC is switched off", async () => {
      const user = userEvent.setup();
      renderModal();
      const rec = await recSwitch();

      await user.click(rec);

      expect(rec).toHaveAttribute("aria-checked", "false");
      expect(screen.getByText(/won't be recorded/i)).toBeInTheDocument();
    });

    it("states the server recording and offers no switch when the namespace records", async () => {
      setEdition("enterprise");
      serveConnectApi(true, true);
      server.use(
        http.get("*/api/vault", () => new HttpResponse(null, { status: 404 })),
      );
      renderModal();

      expect(
        await screen.findByText(/recorded and stored on the server/i),
      ).toBeInTheDocument();
      expect(screen.queryByRole("switch")).not.toBeInTheDocument();
    });

    it("records in this browser on community, where the server never records", async () => {
      serveConnectApi(false, true);
      renderModal();

      await screen.findByRole("group", { name: "Identity" });

      expect(await recSwitch()).toHaveAttribute("aria-checked", "true");
    });
  });

  it("lets the shell open in the browser with the login empty, in an identity namespace", async () => {
    serveConnectApi(false);
    renderModal();

    await screen.findByRole("group", { name: "Identity" });

    expect(
      screen.getByRole("button", { name: "Open in browser" }),
    ).toBeEnabled();
  });

  describe("manual private key", () => {
    it("names the type of a pasted key it cannot sign with", async () => {
      const user = userEvent.setup();
      renderModal();
      await pasteManualKey(user, DSA_PRIVATE_KEY);

      expect(
        screen.getByText(
          "DSA keys are not supported. Use an RSA, ECDSA or Ed25519 key.",
        ),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Open in browser" }),
      ).toBeDisabled();
    });

    it("drops the pasted key's message when the user switches to a password", async () => {
      const user = userEvent.setup();
      renderModal();
      await pasteManualKey(user, DSA_PRIVATE_KEY);
      await user.click(screen.getByRole("radio", { name: "Password" }));

      expect(
        screen.queryByText(/DSA keys are not supported/),
      ).not.toBeInTheDocument();
    });

    it("drops the submit error when the user edits the key", async () => {
      const user = userEvent.setup();
      renderModal();
      await submitManualKey(user, DSA_ENCRYPTED_KEY, "secret123");
      await screen.findByText(/DSA keys are not supported/);

      await user.clear(screen.getByRole("textbox", { name: "Private key" }));

      expect(
        screen.queryByText(/DSA keys are not supported/),
      ).not.toBeInTheDocument();
    });

    it("says pasted text is not a private key", async () => {
      const user = userEvent.setup();
      renderModal();
      await pasteManualKey(user, "not a key");

      expect(
        screen.getByText("Invalid private key format."),
      ).toBeInTheDocument();
    });

    it("names the type of an encrypted key once the passphrase decrypts it", async () => {
      const user = userEvent.setup();
      renderModal();
      await submitManualKey(user, DSA_ENCRYPTED_KEY, "secret123");

      expect(
        await screen.findByText(
          "DSA keys are not supported. Use an RSA, ECDSA or Ed25519 key.",
        ),
      ).toBeInTheDocument();
    });
  });

  it("says a new browser key will be added when this browser has none", async () => {
    serveConnectApi(false);
    renderModal();

    expect(
      await screen.findByRole("group", { name: "Identity" }),
    ).toHaveAccessibleDescription(/adds it to your SSH identities/i);
  });
});

describe("ConnectModal in the friendly interface", () => {
  beforeEach(() => {
    seedAuthStore({ name: "gustavo", email: "gustavo@shellhub.io" });
    useLastLoginStore.setState({ logins: {} });
    useInterfaceStore.getState().setInterface("friendly");
  });
  afterEach(() => useInterfaceStore.getState().setInterface("classic"));

  const renderInline = (props: Partial<ComponentProps<typeof ConnectModal>>) =>
    render(
      <ConnectModal
        open
        onClose={vi.fn()}
        deviceUid="dev-1"
        deviceName="rustagent"
        sshid="dev.rustagent@localhost"
        {...props}
      />,
      { wrapper: createTestWrapper({ initialEntries: ["/devices"] }) },
    );

  it("starts on the login, with a prompt that follows it", async () => {
    serveConnectApi(false);
    renderInline({});

    const login = await screen.findByRole("textbox", {
      name: /Which user of the device/,
    });
    expect(login).toHaveValue("");
    await waitFor(() => expect(login).toHaveFocus());
    expect(screen.getByText("root@rustagent")).toBeInTheDocument();
    await userEvent.setup().type(login, "deploy");
    expect(screen.getByText("deploy@rustagent")).toBeInTheDocument();
  });

  it("fills in the last login, selected so that typing replaces it", async () => {
    const user = userEvent.setup();
    serveConnectApi(false);
    useLastLoginStore.getState().remember("dev-1", "deploy");
    renderInline({});

    const login = await screen.findByRole("textbox", {
      name: /Which user of the device/,
    });
    await waitFor(() => expect(login).toHaveValue("deploy"));
    await user.keyboard("root");
    expect(login).toHaveValue("root");
  });

  it("says so when the browser cannot hold a key", async () => {
    const user = userEvent.setup();
    serveConnectApi(false);
    renderInline({});

    await user.click(await screen.findByRole("button", { name: "Connect" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "can't hold an SSH key",
    );
  });

  it("tells why the last try failed and asks again", async () => {
    serveConnectApi(false);
    useLastLoginStore.getState().remember("dev-1", "deploy");
    renderInline({
      login: "root",
      problem: {
        message: "You do not have permission to access this device.",
        hints: [],
        links: [{ label: "Access policies", to: "/access-policies" }],
      },
    });

    expect(
      await screen.findByRole("textbox", { name: /Which user of the device/ }),
    ).toHaveValue("root");
    expect(screen.getByText(/do not have permission/)).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Access policies" }),
    ).toHaveAttribute("href", "/access-policies");
  });

  it("asks a legacy namespace for the device password before it opens", async () => {
    const user = userEvent.setup();
    serveConnectApi(true);
    renderModal();

    const password = await screen.findByLabelText("Device password");
    const open = screen.getByRole("button", { name: "Connect" });
    expect(open).toBeDisabled();
    await user.type(password, "secret");
    expect(open).toBeEnabled();
  });
});
