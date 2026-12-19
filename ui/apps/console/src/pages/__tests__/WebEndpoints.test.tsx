import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { server, jsonWithTotal } from "@/tests/msw";
import { createTestWrapper } from "@/tests/wrapper";
import { mockDevice, mockWebEndpoint } from "@/tests/factories";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { defaultHandlers } from "@/tests/handlers";
import { decodeB64url } from "@/tests/decodeB64url";
import WebEndpoints from "../WebEndpoints";

vi.mock("@/hooks/useResetOnOpen");

vi.mock("@/hooks/useDebouncedValue", () => ({
  useDebouncedValue: vi.fn(<T,>(value: T) => value),
}));

import { useDebouncedValue } from "@/hooks/useDebouncedValue";

const mockUseDebouncedValue = vi.mocked(useDebouncedValue);

function ep(address: string) {
  return mockWebEndpoint({ address, full_address: address });
}

function renderPage(initialEntries: string[] = ["/"]) {
  return render(<WebEndpoints />, {
    wrapper: createTestWrapper({ initialEntries }),
  });
}

let lastRequestUrl: URL | null;

function setEndpoints(endpoints: ReturnType<typeof ep>[], total?: number) {
  server.use(
    http.get("*/api/web-endpoints", ({ request }) => {
      lastRequestUrl = new URL(request.url);
      return jsonWithTotal(endpoints, total ?? endpoints.length);
    }),
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  lastRequestUrl = null;
  seedAuthStore();
  setEndpoints([]);
  server.use(...defaultHandlers);
  server.use(
    http.delete(
      "*/api/web-endpoints/:address",
      () => new HttpResponse(null, { status: 204 }),
    ),
    http.post("*/api/web-endpoints", () =>
      HttpResponse.json(ep("new.example.com")),
    ),
    http.get("*/api/devices", () => jsonWithTotal([])),
  );
  mockUseDebouncedValue.mockImplementation(<T,>(v: T) => v);
});

describe("WebEndpoints — pagination count / controls decoupling", () => {
  it("shows the count but no Prev/Next controls when only one page exists", async () => {
    setEndpoints([ep("ep1.example.com")], 1);
    renderPage();
    expect(await screen.findByText(/1 endpoint/i)).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /previous page/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /next page/i }),
    ).not.toBeInTheDocument();
  });

  it("shows Prev/Next controls and the count when multiple pages exist", async () => {
    const endpoints = Array.from({ length: 10 }, (_, i) =>
      ep(`ep${i + 1}.example.com`),
    );
    setEndpoints(endpoints, 15);
    renderPage();
    expect(await screen.findByText(/15 endpoints/i)).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /previous page/i }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /next page/i }),
    ).toBeInTheDocument();
  });

  it("does not show the Pagination nav when there are no endpoints", async () => {
    renderPage();
    await waitFor(() => expect(lastRequestUrl).not.toBeNull());
    expect(screen.queryByText(/0 endpoints/i)).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /previous page/i }),
    ).not.toBeInTheDocument();
  });

  it("does not flash a '0 endpoints' count while a search request is in-flight", () => {
    mockUseDebouncedValue.mockReturnValue("some-query");
    server.use(http.get("*/api/web-endpoints", () => new Promise(() => {})));
    renderPage();
    expect(screen.queryByText(/0 endpoints/i)).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: /previous page/i }),
    ).not.toBeInTheDocument();
  });
});

async function openEndpointModal(user: ReturnType<typeof userEvent.setup>) {
  setEndpoints([ep("ep1.example.com")], 1);
  renderPage();
  await user.click(
    await screen.findByRole("button", { name: /new endpoint/i }),
  );
}

describe("WebEndpoints — modal toggles", () => {
  it.each([/set expiration/i, /uses https/i])(
    "exposes %s as a switch whose aria-checked flips on click",
    async (name) => {
      const user = userEvent.setup();
      await openEndpointModal(user);
      const toggle = screen.getByRole("switch", { name });
      expect(toggle).toHaveAttribute("aria-checked", "false");
      expect(toggle).not.toHaveAttribute("aria-pressed");

      await user.click(toggle);

      expect(toggle).toHaveAttribute("aria-checked", "true");
    },
  );
});

describe("WebEndpoints — address search", () => {
  it("filters on the trimmed address", async () => {
    renderPage(["/?search=%20%20ep1.example%20%20"]);
    await waitFor(() => expect(lastRequestUrl).not.toBeNull());
    expect(decodeB64url(lastRequestUrl!.searchParams.get("filter")!)).toEqual([
      {
        type: "property",
        params: { name: "address", operator: "contains", value: "ep1.example" },
      },
    ]);
  });

  it("sends no filter for a blank search", async () => {
    renderPage(["/?search=%20%20%20"]);
    await waitFor(() => expect(lastRequestUrl).not.toBeNull());
    expect(lastRequestUrl!.searchParams.has("filter")).toBe(false);
  });
});

describe("WebEndpoints — while a new search loads after an empty one", () => {
  const searchField = () =>
    screen.getByLabelText("Search web endpoints by address");

  async function showNoMatchesThenHang() {
    renderPage(["/?search=nomatch"]);
    await screen.findByText(/No endpoints matching/);
    let requests = 0;
    server.use(
      http.get("*/api/web-endpoints", () => {
        requests++;
        return new Promise(() => {});
      }),
    );
    return () => requests;
  }

  it("does not show no-results for the new search before it answers", async () => {
    const user = userEvent.setup();
    const requests = await showNoMatchesThenHang();

    await user.type(searchField(), "x");

    await waitFor(() => expect(requests()).toBeGreaterThan(0));
    expect(screen.queryByText(/No endpoints matching/)).not.toBeInTheDocument();
  });

  it("does not show the first-endpoint splash when the search is cleared", async () => {
    const user = userEvent.setup();
    const requests = await showNoMatchesThenHang();

    await user.clear(searchField());

    await waitFor(() => expect(requests()).toBeGreaterThan(0));
    expect(
      screen.queryByText("Create your first endpoint"),
    ).not.toBeInTheDocument();
  });
});

describe("WebEndpoints — list error", () => {
  it("does not show the first-endpoint splash when the list fails to load", async () => {
    server.use(
      http.get("*/api/web-endpoints", () =>
        HttpResponse.json({}, { status: 500 }),
      ),
    );
    renderPage();

    await screen.findByRole("alert");
    expect(
      screen.queryByText("Create your first endpoint"),
    ).not.toBeInTheDocument();
  });
});

describe("WebEndpoints — role", () => {
  it("does not list endpoints for a role that may not connect to devices", async () => {
    seedAuthStore({ role: "observer" });
    renderPage();

    expect(
      await screen.findByText(/only members who can connect to devices/i),
    ).toBeInTheDocument();
    expect(lastRequestUrl).toBeNull();
  });
});

describe("WebEndpoints — custom TTL", () => {
  async function fillFormWithCustomTTL(value: string) {
    server.use(
      http.get("*/api/devices", () =>
        jsonWithTotal([mockDevice({ uid: "dev-1", name: "web-server" })]),
      ),
    );
    const user = userEvent.setup();
    await openEndpointModal(user);
    await user.type(screen.getByPlaceholderText("Search devices..."), "web");
    await user.click(await screen.findByRole("option", { name: /web-server/ }));
    await user.type(screen.getByRole("textbox", { name: "Port" }), "8080");
    await user.click(screen.getByRole("switch", { name: /set expiration/i }));
    await user.click(screen.getByRole("radio", { name: /custom/i }));
    const input = screen.getByRole("textbox", { name: /custom ttl/i });
    await user.clear(input);
    await user.type(input, value);
  }

  it("accepts the largest TTL the server stores", async () => {
    await fillFormWithCustomTTL("2147483647");

    expect(screen.queryByText(/maximum is/i)).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /create endpoint/i }),
    ).toBeEnabled();
  });

  it("refuses a TTL above what the server stores", async () => {
    await fillFormWithCustomTTL("2147483648");

    expect(screen.getByText("Maximum is 2147483647")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: /create endpoint/i }),
    ).toBeDisabled();
  });
});

describe("WebEndpoints — device search", () => {
  let lastDevicesUrl: URL | null;

  beforeEach(() => {
    lastDevicesUrl = null;
    server.use(
      http.get("*/api/devices", ({ request }) => {
        lastDevicesUrl = new URL(request.url);
        return jsonWithTotal(
          lastDevicesUrl.searchParams.has("filter")
            ? [mockDevice({ uid: "matched-uid", name: "custom-field-match" })]
            : [],
        );
      }),
    );
  });

  async function searchDevices(text: string) {
    const user = userEvent.setup();
    renderPage();
    await user.click(
      await screen.findByRole("button", {
        name: /create your first endpoint/i,
      }),
    );
    await user.type(screen.getByPlaceholderText("Search devices..."), text);
  }

  it("asks the server for devices matching the trimmed search", async () => {
    await searchDevices("  far  ");

    await waitFor(() =>
      expect(
        decodeB64url(lastDevicesUrl?.searchParams.get("filter") ?? ""),
      ).toContainEqual(
        expect.objectContaining({
          params: expect.objectContaining({ value: "far" }),
        }),
      ),
    );
  });

  it("lists a device the server finds, even one whose name lacks the search", async () => {
    await searchDevices("far");

    expect(
      await screen.findByRole("option", { name: /custom-field-match/ }),
    ).toBeInTheDocument();
  });
});
