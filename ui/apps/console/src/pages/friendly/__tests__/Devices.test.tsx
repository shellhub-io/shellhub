import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { mockDevice, mockTag } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import Devices from "../Devices";

let asked: URLSearchParams | undefined;

function renderDevices() {
  render(<Devices />, {
    wrapper: createTestWrapper({ initialEntries: ["/devices"] }),
  });
  return userEvent.setup();
}

beforeEach(() => {
  seedAuthStore({ role: "owner" });
  server.use(
    http.get("*/api/devices", ({ request }) => {
      const query = new URL(request.url).searchParams;
      if (query.get("status") !== "accepted") return jsonWithTotal([]);
      asked = query;
      return jsonWithTotal([
        mockDevice({
          uid: "on",
          name: "gateway",
          identity: { mac: "AA:BB:CC:DD:EE:FF" },
          tags: [mockTag({ name: "edge" })],
        }),
        mockDevice({ uid: "off", name: "kiosk", online: false }),
      ]);
    }),
    ...defaultHandlers,
  );
});

describe("friendly Devices", () => {
  it("shows a device's tags and MAC, and offers to connect only to one online", async () => {
    renderDevices();

    const online = await screen.findByRole("row", { name: /gateway/ });
    expect(
      within(online).getByRole("button", { name: "Connect to gateway" }),
    ).toBeInTheDocument();
    expect(within(online).getByText("#edge")).toBeInTheDocument();
    expect(within(online).getByText("aa:bb:cc:dd:ee:ff")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Connect to kiosk" }),
    ).not.toBeInTheDocument();
  });

  it("asks the server for the order picked", async () => {
    const user = renderDevices();
    await screen.findByRole("row", { name: /gateway/ });
    expect(asked?.get("sort_by")).toBe("last_seen");

    await user.click(
      within(screen.getByRole("columnheader", { name: /Device/ })).getByText(
        "Device",
      ),
    );

    await waitFor(() => expect(asked?.get("sort_by")).toBe("name"));
  });

  it("leads to the device's page from its name", async () => {
    renderDevices();

    expect(await screen.findByRole("link", { name: "kiosk" })).toHaveAttribute(
      "href",
      "/devices/off",
    );
  });

  it("renames a device and changes its tags together", async () => {
    const calls: unknown[] = [];
    server.use(
      http.put("*/api/devices/:uid", async ({ request }) => {
        calls.push(await request.json());
        return new HttpResponse(null, { status: 200 });
      }),
      http.delete("*/api/devices/:uid/tags/:name", ({ params }) => {
        calls.push(`-${String(params.name)}`);
        return new HttpResponse(null, { status: 200 });
      }),
    );
    const user = renderDevices();
    await user.click(
      await screen.findByRole("button", { name: "Edit gateway" }),
    );
    await user.clear(screen.getByLabelText("Name"));
    await user.type(screen.getByLabelText("Name"), "router");
    await user.click(screen.getByRole("button", { name: "edge" }));
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(calls).toEqual([{ name: "router" }, "-edge"]);
  });

  async function pickAll() {
    const user = renderDevices();
    await user.click(
      await screen.findByRole("checkbox", { name: "Select this page" }),
    );
    expect(screen.getByText("2 selected")).toBeInTheDocument();
    return user;
  }

  it("removes the devices picked, and keeps picked the one refused", async () => {
    server.use(
      http.delete("*/api/devices/:uid", ({ params }) =>
        params.uid === "on"
          ? new HttpResponse(null, { status: 200 })
          : HttpResponse.json({}, { status: 500 }),
      ),
    );
    const user = await pickAll();
    await user.click(screen.getByRole("button", { name: "Remove" }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByText("Remove 2 devices?")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Remove" }));

    expect(
      await screen.findByText("1 device could not be removed"),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("kiosk")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(screen.getByText("1 selected")).toBeInTheDocument();
  });

  it("adds a new tag to the devices picked", async () => {
    const made: unknown[] = [];
    const tagged: string[] = [];
    server.use(
      http.post("*/api/tags", async ({ request }) => {
        made.push(await request.json());
        return new HttpResponse(null, { status: 201 });
      }),
      http.post("*/api/devices/:uid/tags/:name", ({ params }) => {
        tagged.push(`${String(params.uid)} ${String(params.name)}`);
        return new HttpResponse(null, { status: 200 });
      }),
    );
    const user = await pickAll();
    await user.click(screen.getByRole("button", { name: "Add tags" }));
    const dialog = screen.getByRole("dialog");
    await user.type(within(dialog).getByLabelText("New tag"), "floor1{Enter}");
    await user.click(within(dialog).getByRole("button", { name: "Add tags" }));

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(made).toEqual([{ name: "floor1" }]);
    expect(tagged).toEqual(["on floor1", "off floor1"]);
  });
});
