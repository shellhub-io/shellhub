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
    const onClose = vi.fn();
    render(
      <SidebarMobileDrawer open onClose={onClose}>
        <button type="button">Devices</button>
      </SidebarMobileDrawer>,
    );

    screen.getByRole("button", { name: "Devices" }).focus();
    await userEvent.keyboard("{Escape}");

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("ignores Escape while closed", async () => {
    const onClose = vi.fn();
    render(
      <SidebarMobileDrawer open={false} onClose={onClose}>
        <button type="button">Devices</button>
      </SidebarMobileDrawer>,
    );

    await userEvent.keyboard("{Escape}");

    expect(onClose).not.toHaveBeenCalled();
  });
});
