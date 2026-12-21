import { render, screen, within } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import type { SshIdentity } from "@/client";
import SSHApproval from "@/pages/SSHApproval";
import { useAuthStore } from "@/stores/authStore";
import { mockSshApproval } from "@/tests/factories";
import { jsonWithTotal, server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import SSHIdentities from "../index";

vi.mock("../IdentityModal", () => ({ default: () => null }));

const mockBrowserKeyFingerprint = vi.fn<() => string | null>();

// eslint-disable-next-line conventions/no-own-module-mock -- jsdom has no IndexedDB, where the browser key is kept
vi.mock("@/hooks/useBrowserKey", () => ({
  useBrowserKeyFingerprint: () => mockBrowserKeyFingerprint(),
}));

const FINGERPRINT = "SHA256:hHmU2OTPQjhAKm3ecpf4iw3lqWNCWaFbG1kBje0kn0";

function identity(overrides: Partial<SshIdentity> = {}): SshIdentity {
  return {
    id: "id1",
    principal_id: "user1",
    principal_name: "John Doe",
    principal_email: "john@example.com",
    principal_type: "user",
    fingerprint: FINGERPRINT,
    name: "Chrome 149 on Linux",
    source: "browser",
    created_at: "2026-01-01T00:00:00.000Z",
    last_used_at: null,
    single_use: false,
    ...overrides,
  };
}

function renderList(identities: SshIdentity[]) {
  server.use(
    http.get("*/api/ssh-identities", () => HttpResponse.json(identities)),
  );

  return renderPage();
}

function renderPage() {
  return render(
    <MemoryRouter>
      <SSHIdentities />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

async function approveFirstKey(user: UserEvent, confirmationCode: string) {
  let identities: SshIdentity[] = [];
  server.use(
    http.get("*/api/ssh-identities", () => HttpResponse.json(identities)),
    http.get("*/api/namespaces", () => jsonWithTotal([])),
    http.get("*/api/ssh-approvals/:code", () =>
      HttpResponse.json(mockSshApproval({ fingerprint: FINGERPRINT })),
    ),
    http.post("*/api/ssh-approvals/:code/confirm", () => {
      identities = [identity({ source: "approval" })];
      return HttpResponse.json({ confirmation_code: confirmationCode });
    }),
  );
  render(
    <Routes>
      <Route path="/ssh-identities" element={<SSHIdentities />}>
        <Route path="new/:code" element={<SSHApproval flow="new" />} />
      </Route>
    </Routes>,
    {
      wrapper: createTestWrapper({
        initialEntries: ["/ssh-identities/new/WXYZ2K7Q"],
      }),
    },
  );

  await user.click(await screen.findByRole("button", { name: "Add key" }));
}

function rowFor(name: string) {
  return screen.getByText(name).closest("tr") as HTMLElement;
}

async function openRevoke(user: UserEvent, name: string) {
  await user.click(
    within(rowFor(name)).getByRole("button", { name: /actions for/i }),
  );
  await user.click(screen.getByRole("menuitem", { name: /revoke/i }));
}

beforeEach(() => {
  vi.clearAllMocks();
  mockBrowserKeyFingerprint.mockReturnValue(null);
  useAuthStore.setState({ userId: "user1" });
  server.use(http.get("*/api/ssh-identities", () => HttpResponse.json([])));
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("SSHIdentities", () => {
  it("shows only the caller's own keys until they ask for everyone's", async () => {
    const user = userEvent.setup();

    renderList([
      identity({ id: "a", name: "mine", principal_id: "user1" }),
      identity({ id: "b", name: "theirs", principal_id: "user2" }),
    ]);

    await screen.findByText("mine");
    expect(screen.queryByText("theirs")).not.toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "Everyone" }));

    expect(screen.getByText("theirs")).toBeInTheDocument();
    expect(screen.getByText("mine")).toBeInTheDocument();
  });

  it("offers no filter when the caller can see nobody else's keys", async () => {
    renderList([identity({ id: "a", name: "mine", principal_id: "user1" })]);

    await screen.findByText("mine");

    expect(
      screen.queryByRole("tab", { name: "Everyone" }),
    ).not.toBeInTheDocument();
  });

  it("says where each key came from", async () => {
    renderList([
      identity({ id: "a", name: "chrome", source: "browser" }),
      identity({ id: "b", name: "laptop", source: "manual" }),
      identity({ id: "c", name: "workstation", source: "approval" }),
    ]);

    await screen.findByText("chrome");

    expect(
      within(rowFor("chrome")).getByRole("img", { name: "Browser" }),
    ).toBeInTheDocument();
    expect(
      within(rowFor("laptop")).getByRole("img", { name: "Manual" }),
    ).toBeInTheDocument();
    expect(
      within(rowFor("workstation")).getByRole("img", { name: "At login" }),
    ).toBeInTheDocument();
  });

  it("picks out the key held by the browser in use", async () => {
    mockBrowserKeyFingerprint.mockReturnValue(FINGERPRINT);
    renderList([
      identity({ id: "a", name: "here", source: "browser" }),
      identity({
        id: "b",
        name: "elsewhere",
        source: "browser",
        fingerprint: "SHA256:someotherbrowserkeyvalue",
      }),
    ]);

    await screen.findByText("here");

    expect(
      within(rowFor("here")).getByRole("img", { name: "This browser" }),
    ).toBeInTheDocument();
    expect(
      within(rowFor("elsewhere")).getByRole("img", { name: "Browser" }),
    ).toBeInTheDocument();
  });

  it("shows a shortened fingerprint but keeps the full one available", async () => {
    renderList([identity({ name: "chrome" })]);

    await screen.findByText("chrome");

    const row = rowFor("chrome");
    expect(within(row).queryByText(FINGERPRINT)).not.toBeInTheDocument();
    expect(within(row).getByText(/^SHA256:hHmU2OTPQjhA/)).toBeInTheDocument();
    expect(within(row).getByTitle(FINGERPRINT)).toBeInTheDocument();
  });

  it("tells the truth about what revoking a browser key does", async () => {
    const user = userEvent.setup();
    renderList([identity({ name: "chrome", source: "browser" })]);

    await screen.findByText("chrome");
    await openRevoke(user, "chrome");

    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(/that browser registers a new key/i);
    expect(dialog).not.toHaveTextContent(/needs approval again/i);
  });

  it("warns in the first person when revoking this browser's own key", async () => {
    const user = userEvent.setup();
    mockBrowserKeyFingerprint.mockReturnValue(FINGERPRINT);
    renderList([identity({ name: "here", source: "browser" })]);

    await screen.findByText("here");
    await openRevoke(user, "here");

    expect(screen.getByRole("dialog")).toHaveTextContent(
      /this browser registers a new key/i,
    );
  });

  it("tells the truth about what revoking a manually added key does", async () => {
    const user = userEvent.setup();
    renderList([identity({ name: "laptop", source: "manual" })]);

    await screen.findByText("laptop");
    await openRevoke(user, "laptop");

    expect(screen.getByRole("dialog")).toHaveTextContent(
      /needs approval again/i,
    );
  });

  it("keeps the confirmation code on screen when the approved key is the first one", async () => {
    await approveFirstKey(userEvent.setup(), "ABCD2345");

    expect(
      await screen.findByRole("status", { name: "Confirmation code" }),
    ).toHaveTextContent("ABCD 2345");
  });

  it("copies the confirmation code without the display space", async () => {
    vi.stubGlobal("isSecureContext", true);
    const user = userEvent.setup();
    await approveFirstKey(user, "ABCD2345");
    const dialog = within(await screen.findByRole("dialog"));

    await user.click(await dialog.findByRole("button", { name: "Copy" }));

    expect(
      await dialog.findByRole("button", { name: "Copied" }),
    ).toBeInTheDocument();
    expect(await navigator.clipboard.readText()).toBe("ABCD2345");
  });
});

describe("SSHIdentities — list error", () => {
  it("does not show the first-key splash when the list fails to load", async () => {
    server.use(
      http.get("*/api/ssh-identities", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );
    renderPage();

    await screen.findByRole("alert");
    expect(
      screen.queryByText(/A key becomes an identity the first time/),
    ).not.toBeInTheDocument();
  });
});
