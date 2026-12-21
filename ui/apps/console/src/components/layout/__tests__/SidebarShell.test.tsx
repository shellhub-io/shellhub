vi.unmock("@/hooks/useFocusTrap");

import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ComponentProps } from "react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { isInert } from "@/tests/inert";
import SidebarShell, { SidebarMobileDrawer } from "../SidebarShell";

type SidebarShellProps = ComponentProps<typeof SidebarShell>;

function renderSidebarShell(overrides: Partial<SidebarShellProps> = {}) {
  const props: SidebarShellProps = {
    expanded: true,
    ariaLabel: "Test navigation",
    logoHref: "/dashboard",
    account: <span>Account</span>,
    children: <span>Navigation item</span>,
    ...overrides,
  };

  return render(
    <MemoryRouter>
      <SidebarShell {...props} />
    </MemoryRouter>,
  );
}

describe("SidebarShell", () => {
  it("names the logo link and keeps the mark out of the accessibility tree", () => {
    renderSidebarShell();

    expect(screen.getByRole("link", { name: "ShellHub" })).toBeInTheDocument();
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
  });

  it("leaves only the logo usable once the page frame covers it", () => {
    renderSidebarShell({ covered: true });

    expect(screen.getByRole("link", { name: "ShellHub" })).toBeInTheDocument();
    expect(
      screen.getByRole("navigation", { name: "Test navigation" }),
    ).toHaveAttribute("inert");
    expect(isInert(screen.getByText("Account"))).toBe(true);
  });
});

describe("SidebarMobileDrawer", () => {
  it("closes on Escape from inside the drawer while open", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <SidebarMobileDrawer open onClose={onClose}>
        <button type="button">Devices</button>
      </SidebarMobileDrawer>,
    );

    screen.getByRole("button", { name: "Devices" }).focus();
    await user.keyboard("{Escape}");

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("keeps Tab inside the drawer while open", async () => {
    const user = userEvent.setup();
    render(
      <>
        <button type="button">Page</button>
        <SidebarMobileDrawer open onClose={vi.fn()}>
          <button type="button">Devices</button>
          <button type="button">Sessions</button>
        </SidebarMobileDrawer>
      </>,
    );
    const devices = screen.getByRole("button", { name: "Devices" });
    const sessions = screen.getByRole("button", { name: "Sessions" });

    await vi.waitFor(() => expect(devices).toHaveFocus());
    await user.tab();
    expect(sessions).toHaveFocus();
    await user.tab();
    expect(devices).toHaveFocus();
    await user.tab({ shift: true });
    expect(sessions).toHaveFocus();
  });

  it("gives focus back to what held it when the drawer closes", async () => {
    const drawer = (open: boolean) => (
      <>
        <button type="button">Menu</button>
        <SidebarMobileDrawer open={open} onClose={vi.fn()}>
          <button type="button">Devices</button>
        </SidebarMobileDrawer>
      </>
    );
    const { rerender } = render(drawer(false));
    const menu = screen.getByRole("button", { name: "Menu" });
    menu.focus();

    rerender(drawer(true));
    await vi.waitFor(() =>
      expect(screen.getByRole("button", { name: "Devices" })).toHaveFocus(),
    );
    rerender(drawer(false));

    expect(menu).toHaveFocus();
  });

  it("ignores Escape while closed", async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <SidebarMobileDrawer open={false} onClose={onClose}>
        <button type="button">Devices</button>
      </SidebarMobileDrawer>,
    );

    await user.keyboard("{Escape}");

    expect(onClose).not.toHaveBeenCalled();
  });
});
