import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { LocationsMapProps } from "@/pages/device-map/mapModel";
import { mockDevice } from "@/tests/factories";
import { defaultHandlers } from "@/tests/handlers";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import DeviceMap from "../DeviceMap";

// eslint-disable-next-line conventions/no-own-module-mock -- spots are picked on a canvas that MapLibre draws with WebGL, so jsdom has nothing to click
vi.mock("@/pages/device-map/MapLibreMap", () => ({
  default: ({ mode, onSelect }: LocationsMapProps) => (
    <button
      type="button"
      onClick={() =>
        onSelect?.({
          bounds: [8.5349, 47.3749, 8.5451, 47.3851],
          devices: 2,
          online: 1,
          places: 1,
        })
      }
    >
      Zurich, showing {mode}
    </button>
  ),
}));

function renderMap() {
  server.use(
    ...defaultHandlers,
    http.get("*/api/devices/locations", () =>
      HttpResponse.json(
        [{ latitude: 47.38, longitude: 8.54, devices: 2, online: 1 }],
        { headers: { "X-GeoIP-Source": "dbip" } },
      ),
    ),
    http.get("*/api/devices", () =>
      jsonWithTotal([mockDevice({ uid: "web", name: "web-01" })]),
    ),
  );
  render(<DeviceMap />, {
    wrapper: createTestWrapper({ initialEntries: ["/dashboard/map"] }),
  });
  return userEvent.setup();
}

beforeEach(() => {
  seedAuthStore();
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(
    {} as WebGL2RenderingContext,
  );
});

describe("DeviceMap", () => {
  it("lists the devices at the spot picked, each leading to its page", async () => {
    const user = renderMap();

    await user.click(await screen.findByRole("button", { name: /^Zurich/ }));

    const here = within(
      await screen.findByRole("complementary", { name: "Devices here" }),
    );
    expect(await here.findByText("2 devices here")).toBeInTheDocument();
    expect(await here.findByRole("link", { name: /web-01/ })).toHaveAttribute(
      "href",
      "/devices/web",
    );

    await user.keyboard("{Escape}");
    expect(screen.queryByRole("complementary")).not.toBeInTheDocument();
  });

  it("shows only the devices online when asked to", async () => {
    const user = renderMap();

    await user.click(await screen.findByRole("button", { name: /^Online/ }));

    expect(
      await screen.findByRole("button", { name: "Zurich, showing online" }),
    ).toBeInTheDocument();
  });
});
