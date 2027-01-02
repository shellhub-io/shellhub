import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import type { ContainerHost } from "@/client";
import { mockContainerHost } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import ContainerHosts from "../index";

beforeEach(() => {
  seedAuthStore();
  server.use(
    ...defaultHandlers,
    http.get("*/info", () =>
      HttpResponse.json({
        version: "v1",
        endpoints: { api: "hub.test", ssh: "hub.test:2220" },
      }),
    ),
  );
});

function serve(hosts: ContainerHost[]) {
  server.use(
    http.get("*/api/containers/hosts", () => HttpResponse.json(hosts)),
  );
  render(<ContainerHosts />, {
    wrapper: createTestWrapper({ initialEntries: ["/containers/hosts"] }),
  });
  return userEvent.setup();
}

describe("ContainerHosts", () => {
  it("shows the engine, the machine and how many containers run", async () => {
    serve([mockContainerHost({})]);
    const row = await screen.findByRole("row", { name: /server-1/ });

    for (const fact of [
      "Docker 29.10.2",
      "Debian 13",
      "12 CPUs, 32 GB",
      "2 of 3 running",
    ])
      expect(within(row).getByText(fact)).toBeInTheDocument();
    expect(
      within(row).getByRole("link", { name: "2 of 3 running" }),
    ).toHaveAttribute("href", "/containers?host=d1");
  });

  it("gives commands ready to run", async () => {
    const user = serve([mockContainerHost({})]);
    await user.click(await screen.findByRole("button", { name: "Connect" }));

    const dialog = await screen.findByRole("dialog", {
      name: "Connect to server-1",
    });
    for (const command of [
      "shellhub docker my-namespace.server-1 ps",
      "shellhub docker my-namespace.server-1 --add-context",
      "docker -H ssh://+docker@my-namespace.server-1@hub.test:2220 ps",
    ])
      expect(await within(dialog).findByText(command)).toBeInTheDocument();
  });

  it("shows a host the person's policies do not open, without a way to connect", async () => {
    serve([mockContainerHost({ can_connect: false })]);
    const row = await screen.findByRole("row", { name: /server-1/ });

    expect(within(row).getByText("2 of 3 running")).toBeInTheDocument();
    expect(within(row).getByText("No access")).toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
  });

  it("says how a device becomes a host", async () => {
    const user = serve([]);
    await user.click(await screen.findByRole("button", { name: "Add Host" }));

    const dialog = await screen.findByRole("dialog", { name: "Add a host" });
    expect(
      within(dialog).getByRole("link", { name: "Add Device" }),
    ).toHaveAttribute("href", "/devices/add");
  });

  it("keeps an offline host, without a way to connect", async () => {
    serve([mockContainerHost({ online: false, engine: null })]);
    const row = await screen.findByRole("row", { name: /server-1/ });

    expect(within(row).getByText("Offline")).toBeInTheDocument();
    expect(within(row).queryByRole("button")).not.toBeInTheDocument();
  });
});
