import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useLocation } from "react-router-dom";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ChatwootContext, type ChatwootHandle } from "@/hooks/useChatwoot";
import { useAuthStore } from "@/stores/authStore";
import { useSignOutStore } from "@/stores/signOutStore";
import { useWorkspaceTabsStore } from "@/stores/workspaceTabsStore";
import { SignOutHandedOver } from "@/tests/CurrentUrl";
import { server, jsonWithTotal } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import AccountMenuItems from "../AccountMenuItems";
import SignOutHost from "../SignOutHost";

function LocationProbe() {
  return <div data-testid="location">{useLocation().pathname}</div>;
}

function renderItems(
  status: ChatwootHandle["status"] | null,
  handlers: { openWidget?: () => void; onHelpNeedsPlan?: () => void } = {},
) {
  const items = (
    <>
      <AccountMenuItems
        onDone={vi.fn()}
        onHelpNeedsPlan={handlers.onHelpNeedsPlan}
      />
      <SignOutHost />
      <LocationProbe />
      <SignOutHandedOver />
    </>
  );
  return render(
    status === null ? (
      items
    ) : (
      <ChatwootContext.Provider
        value={{ status, openWidget: handlers.openWidget ?? vi.fn() }}
      >
        {items}
      </ChatwootContext.Provider>
    ),
    { wrapper: createTestWrapper({ initialEntries: ["/"] }) },
  );
}

beforeEach(() => {
  seedAuthStore();
  useSignOutStore.setState({ offer: null });
  server.use(http.get("*/api/namespaces", () => jsonWithTotal([])));
});

describe("AccountMenuItems preferences", () => {
  it("opens this browser's preferences", async () => {
    const user = userEvent.setup();
    useWorkspaceTabsStore.setState({ tabs: [], failures: {} });
    renderItems(null);

    await user.click(screen.getByRole("button", { name: "Preferences" }));

    expect(screen.getByTestId("location")).toHaveTextContent("/preferences");
  });
});

describe("AccountMenuItems getting help", () => {
  it("is left out where there is no support provider", () => {
    renderItems(null);

    expect(screen.queryByText("Getting Help")).not.toBeInTheDocument();
  });

  it("is left out when support is unavailable", () => {
    renderItems("unavailable");

    expect(screen.queryByText("Getting Help")).not.toBeInTheDocument();
  });

  it("points outside cloud to the issue tracker, in a new tab", () => {
    renderItems("non-cloud");

    const link = screen.getByRole("link", { name: "Getting Help" });
    expect(link).toHaveAttribute(
      "href",
      "https://github.com/shellhub-io/shellhub/issues/new/choose",
    );
    expect(link).toHaveAttribute("target", "_blank");
    expect(link).toHaveAttribute("rel", "noopener noreferrer");
  });

  it("opens the chat on a plan with support", async () => {
    const user = userEvent.setup();
    const openWidget = vi.fn();
    renderItems("ready", { openWidget });

    await user.click(screen.getByRole("button", { name: "Getting Help" }));

    expect(openWidget).toHaveBeenCalledOnce();
  });

  it("offers the upgrade on a plan without support, never the chat", async () => {
    const user = userEvent.setup();
    const openWidget = vi.fn();
    const onHelpNeedsPlan = vi.fn();
    renderItems("no-subscription", { openWidget, onHelpNeedsPlan });

    await user.click(screen.getByRole("button", { name: "Getting Help" }));

    expect(onHelpNeedsPlan).toHaveBeenCalledOnce();
    expect(openWidget).not.toHaveBeenCalled();
  });

  it("does nothing while the chat is still loading", async () => {
    const user = userEvent.setup();
    const openWidget = vi.fn();
    renderItems("loading", { openWidget });

    await user.click(screen.getByRole("button", { name: "Getting Help" }));

    expect(openWidget).not.toHaveBeenCalled();
  });
});

describe("AccountMenuItems logout", () => {
  function offerSignOut() {
    server.use(
      http.get("*/api/auth/sign-out", () =>
        HttpResponse.json({
          provider: "Acme Corp",
          url: "http://idp.test/logout",
        }),
      ),
    );
  }

  function providerSession() {
    seedAuthStore({ providerSignIn: true });
    offerSignOut();
  }

  it("signs a provider session out of ShellHub only, unless asked for more", async () => {
    const user = userEvent.setup();
    providerSession();
    renderItems(null);

    await user.click(screen.getByRole("button", { name: "Logout" }));
    expect(
      await screen.findByText("Sign out of ShellHub?"),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("checkbox", { name: /also sign out of acme corp/i }),
    ).not.toBeChecked();
    await user.click(screen.getByRole("button", { name: "Sign out" }));

    await waitFor(() =>
      expect(screen.getByTestId("location")).toHaveTextContent("/login"),
    );
    expect(
      screen.getByRole("status", { name: "Sign-out handed over" }),
    ).toHaveTextContent("true");
  });

  it("signs out of the provider too when the box is ticked", async () => {
    const originalLocation = window.location;
    Object.defineProperty(window, "location", {
      writable: true,
      value: { ...originalLocation, assign: vi.fn() },
    });

    try {
      const user = userEvent.setup();
      providerSession();
      renderItems(null);

      await user.click(screen.getByRole("button", { name: "Logout" }));
      await user.click(
        await screen.findByRole("checkbox", {
          name: /also sign out of acme corp/i,
        }),
      );
      await user.click(screen.getByRole("button", { name: "Sign out" }));

      expect(window.location.assign).toHaveBeenCalledWith(
        "http://idp.test/logout",
      );
      expect(useAuthStore.getState().token).toBeNull();
    } finally {
      Object.defineProperty(window, "location", {
        writable: true,
        value: originalLocation,
      });
    }
  });

  it("signs straight out when the provider's sign-out is not a web URL", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: true });
    server.use(
      http.get("*/api/auth/sign-out", () =>
        HttpResponse.json({
          provider: "Hostile",
          url: "javascript:alert(1)//",
        }),
      ),
    );
    renderItems(null);

    await user.click(screen.getByRole("button", { name: "Logout" }));

    await waitFor(() =>
      expect(screen.getByTestId("location")).toHaveTextContent("/login"),
    );
    expect(screen.queryByText("Sign out of ShellHub?")).not.toBeInTheDocument();
  });

  it("cancels the sign-out when the dialog is dismissed", async () => {
    const user = userEvent.setup();
    providerSession();
    renderItems(null);

    await user.click(screen.getByRole("button", { name: "Logout" }));
    await screen.findByText("Sign out of ShellHub?");
    await user.click(screen.getByRole("button", { name: "Cancel" }));

    await waitFor(() =>
      expect(
        screen.queryByText("Sign out of ShellHub?"),
      ).not.toBeInTheDocument(),
    );
    expect(useAuthStore.getState().token).not.toBeNull();
  });

  it("asks nothing of a session that came in by password", async () => {
    const user = userEvent.setup();
    seedAuthStore({ providerSignIn: false });
    offerSignOut();
    renderItems(null);

    await user.click(screen.getByRole("button", { name: "Logout" }));

    await waitFor(() =>
      expect(screen.getByTestId("location")).toHaveTextContent("/login"),
    );
    expect(screen.queryByText("Sign out of ShellHub?")).not.toBeInTheDocument();
  });
});
