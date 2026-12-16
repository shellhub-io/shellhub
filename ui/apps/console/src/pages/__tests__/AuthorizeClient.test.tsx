import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Route, Routes } from "react-router-dom";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { CurrentUrl, SignOutHandedOver } from "@/tests/CurrentUrl";
import { mockNamespace } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { useAuthStore } from "@/stores/authStore";
import ProtectedRoute from "@/components/common/ProtectedRoute";
import AuthorizeClient from "../AuthorizeClient";

const REQUEST = "*/api/oauth/requests/req-1";
const DEV = mockNamespace({ name: "dev", tenant_id: "tenant-dev" });
const PROD = mockNamespace({ name: "prod", tenant_id: "tenant-prod" });

function renderPage() {
  return render(
    <Routes>
      <Route element={<ProtectedRoute />}>
        <Route path="/authorize/:id" element={<AuthorizeClient />} />
      </Route>
      <Route
        path="/login"
        element={
          <>
            <CurrentUrl />
            <SignOutHandedOver />
          </>
        }
      />
    </Routes>,
    { wrapper: createTestWrapper({ initialEntries: ["/authorize/req-1"] }) },
  );
}

function pending(reauth = false, clientName = "Claude") {
  server.use(
    http.get(REQUEST, () =>
      HttpResponse.json({
        client_name: clientName,
        client_host: "claude.ai",
        kind: "ai_client",
        built_in: false,
        machine: "",
        machine_name: "",
        namespaces: [],
        reauth,
      }),
    ),
    http.get("*/api/namespaces", () => jsonWithTotal([DEV, PROD])),
  );
}

describe("AuthorizeClient", () => {
  const originalLocation = window.location;

  beforeEach(() => {
    Object.defineProperty(window, "location", {
      writable: true,
      value: { ...originalLocation, assign: vi.fn() },
    });
  });

  afterEach(() => {
    Object.defineProperty(window, "location", {
      writable: true,
      value: originalLocation,
    });
    useAuthStore.setState({ token: null });
  });

  it("sends a visitor who is not signed in to sign in and back here", async () => {
    useAuthStore.setState({ token: null });
    renderPage();

    expect(
      await screen.findByRole("status", { name: "URL" }),
    ).toHaveTextContent("/login?redirect=%2Fauthorize%2Freq-1");
  });

  it("keeps a client name with right-to-left text from reordering the request", async () => {
    seedAuthStore({ tenant: "tenant-dev" });
    pending(false, "\u202eevil");
    renderPage();

    const lead = await screen.findByText(/asks to act as you in ShellHub/);
    const name = lead.querySelector("bdi");
    expect(name).not.toBeNull();
    expect(name).toHaveTextContent("\u202eevil");
  });

  it("presents the command line on a named machine as ShellHub's own", async () => {
    seedAuthStore({ tenant: "tenant-dev" });
    server.use(
      http.get(REQUEST, () =>
        HttpResponse.json({
          client_name: "ShellHub command line",
          client_host: "127.0.0.1",
          kind: "command_line",
          built_in: true,
          machine: "SHA256:Y0f3n8Ne6sCqH1k4W2p9a7XvJ5r0LmTzQbUdEoGiKsA",
          machine_name: "laptop",
          namespaces: [],
          reauth: false,
        }),
      ),
      http.get("*/api/namespaces", () => jsonWithTotal([DEV, PROD])),
    );
    renderPage();

    expect(
      await screen.findByRole("heading", {
        name: "Sign in the command line on \u2068laptop\u2069",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("Made by ShellHub")).toBeInTheDocument();
    expect(
      screen.getByText(/registers this machine's SSH key/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/AI client/)).not.toBeInTheDocument();
  });

  it("starts from the namespaces the installation already reaches, so signing in again only adds", async () => {
    seedAuthStore({ tenant: "tenant-dev" });
    server.use(
      http.get(REQUEST, () =>
        HttpResponse.json({
          client_name: "ShellHub command line",
          client_host: "127.0.0.1",
          kind: "command_line",
          built_in: true,
          machine: "SHA256:Y0f3n8Ne6sCqH1k4W2p9a7XvJ5r0LmTzQbUdEoGiKsA",
          machine_name: "laptop",
          namespaces: ["tenant-prod"],
          reauth: false,
        }),
      ),
      http.get("*/api/namespaces", () => jsonWithTotal([DEV, PROD])),
    );
    renderPage();

    expect(await screen.findByRole("checkbox", { name: "prod" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "dev" })).not.toBeChecked();
  });

  it("names a client whose name is empty as an unnamed one", async () => {
    seedAuthStore({ tenant: "tenant-dev" });
    pending(false, "");
    renderPage();

    expect(
      await screen.findByRole("heading", {
        name: "Connect \u2068An unnamed AI client\u2069",
      }),
    ).toBeInTheDocument();
  });

  it("allows the client in the ticked namespaces and hands the browser back to it", async () => {
    const user = userEvent.setup();
    seedAuthStore({ tenant: "tenant-dev" });
    pending();
    let allowed: unknown;
    server.use(
      http.post(`${REQUEST}/allow`, async ({ request }) => {
        allowed = await request.json();
        return HttpResponse.json({
          redirect_uri: "http://127.0.0.1:4242/callback?code=c",
        });
      }),
    );
    renderPage();

    expect(
      await screen.findByRole("heading", {
        name: "Connect \u2068Claude\u2069",
      }),
    ).toBeInTheDocument();
    expect(screen.getByText(/claude\.ai/)).toBeInTheDocument();
    expect(screen.getByRole("checkbox", { name: "dev" })).toBeChecked();
    expect(screen.getByRole("checkbox", { name: "prod" })).not.toBeChecked();

    await user.click(screen.getByRole("checkbox", { name: "prod" }));
    await user.click(screen.getByRole("button", { name: "Allow" }));

    await vi.waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith(
        "http://127.0.0.1:4242/callback?code=c",
      ),
    );
    expect(allowed).toEqual({ namespaces: ["tenant-dev", "tenant-prod"] });
  });

  it("allows nothing until a namespace is ticked", async () => {
    const user = userEvent.setup();
    seedAuthStore({ tenant: "tenant-dev" });
    pending();
    renderPage();

    await user.click(await screen.findByRole("checkbox", { name: "dev" }));

    expect(screen.getByRole("button", { name: "Allow" })).toBeDisabled();
  });

  it("hands a refusal back to the client", async () => {
    const user = userEvent.setup();
    seedAuthStore({ tenant: "tenant-dev" });
    pending();
    server.use(
      http.post(`${REQUEST}/deny`, () =>
        HttpResponse.json({
          redirect_uri: "http://127.0.0.1:4242/callback?error=access_denied",
        }),
      ),
    );
    renderPage();

    await user.click(await screen.findByRole("button", { name: "Deny" }));

    await vi.waitFor(() =>
      expect(window.location.assign).toHaveBeenCalledWith(
        "http://127.0.0.1:4242/callback?error=access_denied",
      ),
    );
  });

  it("asks for a fresh sign-in when the server wants one, and comes back here after it", async () => {
    const user = userEvent.setup();
    seedAuthStore({ tenant: "tenant-dev" });
    pending(true);
    server.use(
      http.post(`${REQUEST}/allow`, () =>
        HttpResponse.json({ error: "reauth_required" }, { status: 428 }),
      ),
      http.get("*/api/auth/sign-out", () =>
        HttpResponse.json({ provider: "", url: "" }),
      ),
    );
    renderPage();

    await user.click(await screen.findByRole("button", { name: "Allow" }));
    await user.click(
      await screen.findByRole("button", { name: /sign in again/i }),
    );

    expect(
      await screen.findByRole("status", { name: "URL" }),
    ).toHaveTextContent("/login?redirect=%2Fauthorize%2Freq-1");
    expect(
      screen.getByRole("status", { name: "Sign-out handed over" }),
    ).toHaveTextContent("true");
  });

  it("says when the request lapsed", async () => {
    seedAuthStore();
    server.use(
      http.get(REQUEST, () =>
        HttpResponse.json({ error: "request_not_found" }, { status: 404 }),
      ),
      http.get("*/api/namespaces", () => jsonWithTotal([DEV])),
    );
    renderPage();

    expect(
      await screen.findByText(/lapsed or was already answered/i),
    ).toBeInTheDocument();
  });

  it("refuses a support session", async () => {
    const user = userEvent.setup();
    seedAuthStore({ tenant: "tenant-dev" });
    pending();
    server.use(
      http.post(`${REQUEST}/allow`, () =>
        HttpResponse.json({ error: "impersonated" }, { status: 403 }),
      ),
    );
    renderPage();

    await user.click(await screen.findByRole("button", { name: "Allow" }));

    expect(
      await screen.findByText(/support session cannot connect/i),
    ).toBeInTheDocument();
    expect(window.location.assign).not.toHaveBeenCalled();
  });
});
