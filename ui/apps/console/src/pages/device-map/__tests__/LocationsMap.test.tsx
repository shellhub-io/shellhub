import { render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import LocationsMap from "../LocationsMap";

// eslint-disable-next-line conventions/no-own-module-mock -- the map is a canvas that MapLibre draws with WebGL, so jsdom has nothing to find
vi.mock("@/pages/device-map/MapLibreMap", () => ({
  default: () => <section aria-label="Map" />,
}));

function renderMap() {
  return render(<LocationsMap locations={[]} mode="all" source="dbip" />);
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe("LocationsMap", () => {
  it("says the browser cannot draw the map when it has no WebGL 2", async () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);

    renderMap();

    expect(
      await screen.findByText(/this browser cannot draw the map/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Map" }),
    ).not.toBeInTheDocument();
  });

  it("draws the map when the browser has WebGL 2", async () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(
      {} as WebGL2RenderingContext,
    );

    renderMap();

    expect(
      await screen.findByRole("region", { name: "Map" }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(/this browser cannot draw the map/i),
    ).not.toBeInTheDocument();
  });
});
