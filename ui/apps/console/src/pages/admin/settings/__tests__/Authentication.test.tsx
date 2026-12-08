import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useQuery } from "@tanstack/react-query";
import { server } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockInfo } from "@/tests/factories";
import { getInfoOptions } from "@/client";
import AdminAuthentication from "../Authentication";

const localSpy = vi.fn();
const samlSpy = vi.fn();

function mockSettings({ localEnabled = true, samlEnabled = false } = {}) {
  return {
    local: { enabled: localEnabled },
    saml: samlEnabled
      ? {
          enabled: true,
          name: "Acme SSO",
          auth_url: "http://localhost/api/user/saml/request",
          assertion_url: "http://localhost/api/user/saml/auth",
          idp: { entity_id: "https://idp.example.com/entity" },
        }
      : {
          enabled: false,
          assertion_url: "http://localhost/api/user/saml/auth",
        },
  };
}

function setSettings(settings: ReturnType<typeof mockSettings>) {
  server.use(
    http.get("*/admin/api/authentication", () => HttpResponse.json(settings)),
  );
}

function renderPage() {
  return render(<AdminAuthentication />, { wrapper: createTestWrapper() });
}

async function settlePendingLoad() {
  await waitFor(() =>
    expect(screen.queryByText(/loading settings/i)).not.toBeInTheDocument(),
  );
}

beforeEach(() => {
  localSpy.mockReset();
  samlSpy.mockReset();
  server.use(
    http.put("*/admin/api/authentication/local", async ({ request }) => {
      localSpy({ body: await request.json() });
      return HttpResponse.json({});
    }),
    http.put("*/admin/api/authentication/saml", async ({ request }) => {
      samlSpy({ body: await request.json() });
      return HttpResponse.json({});
    }),
    http.get("*/admin/api/sso/connectors", () => HttpResponse.json([])),
  );
});

describe("AdminAuthentication", () => {
  describe("local authentication", () => {
    it("fires configureLocalAuthentication with the flipped value", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());

      renderPage();
      await settlePendingLoad();

      await user.click(
        screen.getByRole("switch", { name: "Toggle local authentication" }),
      );

      await waitFor(() => {
        expect(localSpy).toHaveBeenCalledWith(
          expect.objectContaining({ body: { enable: false } }),
        );
      });
    });

    it("disables the toggle while the change is pending", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());
      let resolveLocal: (() => void) | undefined;
      server.use(
        http.put(
          "*/admin/api/authentication/local",
          () =>
            new Promise<Response>((resolve) => {
              resolveLocal = () => resolve(HttpResponse.json({}));
            }),
        ),
      );

      renderPage();
      await settlePendingLoad();

      const localToggle = screen.getByRole("switch", {
        name: "Toggle local authentication",
      });
      await user.click(localToggle);

      expect(localToggle).toBeDisabled();

      resolveLocal?.();
      await waitFor(() => expect(localToggle).not.toBeDisabled());
    });
  });

  describe("SAML", () => {
    it("offers SAML in the add menu while it is off, and lists no SAML row", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());

      renderPage();
      await settlePendingLoad();

      expect(
        screen.queryByRole("button", { name: "Edit Acme SSO" }),
      ).not.toBeInTheDocument();
      await user.click(screen.getByRole("button", { name: /add provider/i }));
      expect(
        await screen.findByRole("menuitem", { name: /^SAML/ }),
      ).toBeInTheDocument();
    });

    it("shows the assertion URL to register when SAML is added", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());

      renderPage();
      await settlePendingLoad();

      await user.click(screen.getByRole("button", { name: /add provider/i }));
      await user.click(await screen.findByRole("menuitem", { name: /^SAML/ }));

      expect(
        await screen.findByText("http://localhost/api/user/saml/auth"),
      ).toBeInTheDocument();
    });

    it("lists a configured SAML by its name, type and entity ID host", async () => {
      setSettings(mockSettings({ samlEnabled: true }));

      renderPage();
      await settlePendingLoad();

      expect(screen.getByText("Acme SSO")).toBeInTheDocument();
      expect(screen.getByText("idp.example.com")).toBeInTheDocument();
    });

    it("offers the SAML test sign-in in its form", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings({ samlEnabled: true }));

      renderPage();
      await settlePendingLoad();

      await user.click(screen.getByRole("button", { name: "Edit Acme SSO" }));
      expect(
        await screen.findByRole("link", { name: "Test sign-in" }),
      ).toHaveAttribute("href", "http://localhost/api/user/saml/request");
    });

    it("leaves SAML out of the add menu once it is configured", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings({ samlEnabled: true }));

      renderPage();
      await settlePendingLoad();

      await user.click(screen.getByRole("button", { name: /add provider/i }));
      expect(
        await screen.findByRole("menuitem", { name: "OpenID Connect" }),
      ).toBeInTheDocument();
      expect(
        screen.queryByRole("menuitem", { name: /^SAML/ }),
      ).not.toBeInTheDocument();
    });

    it("turns SAML off when it is removed", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings({ samlEnabled: true }));

      renderPage();
      await settlePendingLoad();

      await user.click(screen.getByRole("button", { name: "Remove Acme SSO" }));
      const dialog = await screen.findByRole("dialog");
      await user.click(within(dialog).getByRole("button", { name: "Remove" }));

      await waitFor(() => {
        expect(samlSpy).toHaveBeenCalledWith(
          expect.objectContaining({
            body: expect.objectContaining({ enable: false }),
          }),
        );
      });
    });

    it("says every method cannot be turned off when the server refuses to remove SAML", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings({ localEnabled: false, samlEnabled: true }));
      server.use(
        http.put("*/admin/api/authentication/saml", () =>
          HttpResponse.json({}, { status: 400 }),
        ),
      );

      renderPage();
      await settlePendingLoad();

      await user.click(screen.getByRole("button", { name: "Remove Acme SSO" }));
      const dialog = await screen.findByRole("dialog");
      await user.click(within(dialog).getByRole("button", { name: "Remove" }));

      expect(
        await screen.findByText("You cannot turn off every way to sign in."),
      ).toBeInTheDocument();
    });
  });

  describe("after a change", () => {
    function ServerInfoReader() {
      useQuery(getInfoOptions());
      return null;
    }

    function renderWithServerInfo() {
      let infoRequests = 0;
      server.use(
        http.get("*/info", () => {
          infoRequests += 1;
          return HttpResponse.json(mockInfo());
        }),
      );
      render(
        <>
          <ServerInfoReader />
          <AdminAuthentication />
        </>,
        { wrapper: createTestWrapper() },
      );
      return () => infoRequests;
    }

    it("loads the server info again after turning local off", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());
      const infoRequests = renderWithServerInfo();
      await settlePendingLoad();
      await waitFor(() => expect(infoRequests()).toBe(1));

      await user.click(
        screen.getByRole("switch", { name: "Toggle local authentication" }),
      );

      await waitFor(() => expect(infoRequests()).toBe(2));
    });

    it("loads the server info again after removing SAML", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings({ samlEnabled: true }));
      const infoRequests = renderWithServerInfo();
      await settlePendingLoad();
      await waitFor(() => expect(infoRequests()).toBe(1));

      await user.click(screen.getByRole("button", { name: "Remove Acme SSO" }));
      const dialog = await screen.findByRole("dialog");
      await user.click(within(dialog).getByRole("button", { name: "Remove" }));

      await waitFor(() => expect(infoRequests()).toBe(2));
    });

    it("loads the server info again after configuring SAML", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());
      const infoRequests = renderWithServerInfo();
      await settlePendingLoad();
      await waitFor(() => expect(infoRequests()).toBe(1));

      await user.click(screen.getByRole("button", { name: /add provider/i }));
      await user.click(await screen.findByRole("menuitem", { name: /^SAML/ }));
      await user.click(screen.getByLabelText(/use metadata url/i));
      await user.type(
        screen.getByLabelText(/idp metadata url/i),
        "https://idp.example.com/metadata.xml",
      );
      await user.click(
        screen.getByRole("button", { name: /save configuration/i }),
      );

      await waitFor(() => expect(infoRequests()).toBe(2));
    });

    it("says every method cannot be turned off when the server refuses", async () => {
      const user = userEvent.setup();
      setSettings(mockSettings());
      server.use(
        http.put("*/admin/api/authentication/local", () =>
          HttpResponse.json({}, { status: 400 }),
        ),
      );

      renderPage();
      await settlePendingLoad();
      await user.click(
        screen.getByRole("switch", { name: "Toggle local authentication" }),
      );

      expect(
        await screen.findByText("You cannot turn off every way to sign in."),
      ).toBeInTheDocument();
    });
  });
});
