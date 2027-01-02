import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Container } from "@/client";
import { useTerminalStore } from "@/stores/terminalStore";
import { mockContainer, mockContainerHost } from "@/tests/factories";
import { jsonWithTotal, server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { createTestWrapper } from "@/tests/wrapper";
import type * as BrowserKeyModule from "@/utils/browserKey";
import type { BrowserKey } from "@/utils/browserKey";
import ContainerTable from "../ContainerTable";

const { held } = vi.hoisted(() => ({
  held: { key: null as BrowserKey | null },
}));

// eslint-disable-next-line conventions/no-own-module-mock -- jsdom has no IndexedDB to hold a key in
vi.mock("@/utils/browserKey", async (importOriginal) => ({
  ...(await importOriginal<typeof BrowserKeyModule>()),
  ensureBrowserKey: () => Promise.resolve(held.key),
  storedBrowserKey: () => Promise.resolve(held.key),
  persistBrowserKey: () => Promise.resolve(),
}));

let asked: URLSearchParams[];

function serve(containers: Container[]) {
  server.use(
    http.get("*/api/containers", ({ request }) => {
      asked.push(new URL(request.url).searchParams);
      return jsonWithTotal(containers);
    }),
  );
}

function open(entry = "/containers", deviceUid?: string) {
  render(<ContainerTable deviceUid={deviceUid} />, {
    wrapper: createTestWrapper({ initialEntries: [entry] }),
  });
  return userEvent.setup();
}

const row = (name: RegExp) => screen.findByRole("row", { name });
const actions = (of: HTMLElement) =>
  within(of)
    .queryAllByRole("button")
    .map((b) => b.getAttribute("aria-label"));

beforeEach(() => {
  asked = [];
  held.key = null;
  useTerminalStore.setState({ sessions: [], windowOrder: [] });
  seedAuthStore();
  server.use(
    http.get("*/api/containers/hosts", () =>
      HttpResponse.json([mockContainerHost({ engine: null })]),
    ),
  );
});

describe("ContainerTable", () => {
  it("offers only what the person may do with each container now", async () => {
    serve([
      mockContainer(),
      mockContainer({ id: "bb", name: "shop-job-1", state: "exited" }),
      mockContainer({
        id: "cc",
        name: "edge-1",
        operations: ["view"],
        host_hold: "privileged mode",
      }),
      mockContainer({ id: "dd", name: "far-1", device_online: false }),
      mockContainer({ id: "ee", name: "pay-1", operations: [], labels: null }),
    ]);
    open();

    expect(actions(await row(/shop-web-1/))).toEqual([
      "Logs of shop-web-1",
      "Terminal in shop-web-1",
      "Restart shop-web-1",
      "Stop shop-web-1",
    ]);
    expect(actions(await row(/shop-job-1/))).toEqual([
      "Logs of shop-job-1",
      "Start shop-job-1",
    ]);
    const edge = await row(/edge-1/);
    expect(actions(edge)).toEqual(["Logs of edge-1"]);
    expect(within(edge).getByText("Reaches the host")).toBeInTheDocument();

    expect(actions(await row(/pay-1/))).toEqual([]);

    const far = await row(/far-1/);
    expect(actions(far)).toEqual([]);
    expect(
      within(far).getByText("Host offline, was running"),
    ).toBeInTheDocument();
  });

  it("asks the server for what the search and the filters say", async () => {
    serve([mockContainer()]);
    const user = open("/containers?host=d1");
    await row(/shop-web-1/);
    expect(asked.at(-1)?.get("device_uid")).toBe("d1");

    await user.type(screen.getByLabelText("Search containers"), "web");
    await user.click(screen.getByText("Stopped"));
    await waitFor(() =>
      expect(Object.fromEntries(asked.at(-1) ?? [])).toMatchObject({
        search: "web",
        state: "stopped",
        device_uid: "d1",
      }),
    );
  });

  it("keeps to one device, whatever the address says", async () => {
    serve([mockContainer()]);
    open("/devices/d2?host=d1", "d2");
    await row(/shop-web-1/);

    expect(asked.at(-1)?.get("device_uid")).toBe("d2");
    expect(
      screen.queryByRole("columnheader", { name: "Host" }),
    ).not.toBeInTheDocument();
  });

  it("names no device user when it acts, and says why it could not", async () => {
    serve([mockContainer()]);
    let query = "unset";
    server.use(
      http.post("*/api/devices/d1/containers/aa/restart", ({ request }) => {
        query = new URL(request.url).search;
        return HttpResponse.json(
          { message: "no container policy lets you operate it" },
          { status: 403 },
        );
      }),
    );
    const user = open();
    await user.click(await screen.findByRole("button", { name: /^restart/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "No container policy lets you operate it.",
    );
    expect(query).toBe("");
  });

  it("opens a container's terminal and its log beside the ones of the devices", async () => {
    serve([mockContainer()]);
    const user = open();
    await user.click(
      await screen.findByRole("button", { name: "Terminal in shop-web-1" }),
    );
    await user.click(
      screen.getByRole("button", { name: "Logs of shop-web-1" }),
    );

    expect(useTerminalStore.getState().sessions).toMatchObject([
      {
        deviceUid: "d1",
        deviceName: "server-1",
        container: { id: "aa", name: "shop-web-1", logs: false },
        state: "minimized",
      },
      {
        container: { id: "aa", name: "shop-web-1", logs: true },
        state: "shown",
      },
    ]);
  });

  const unregistered = () =>
    HttpResponse.json({ message: "register it" }, { status: 428 });

  it("registers the browser when an action needs it, then signs the action", async () => {
    const { privateKey } = await crypto.subtle.generateKey(
      { name: "Ed25519" },
      false,
      ["sign", "verify"],
    );
    held.key = {
      privateKey,
      publicKeyLine: "ssh-ed25519 AAAA",
      fingerprint: "SHA256:mine",
    };
    serve([mockContainer()]);
    let enrolled: unknown;
    let signature: string | null = null;
    server.use(
      http.post("*/api/ssh-identities", async ({ request }) => {
        enrolled = await request.json();
        return HttpResponse.json({}, { status: 201 });
      }),
      http.post("*/api/devices/d1/containers/aa/restart", ({ request }) => {
        signature = request.headers.get("X-ShellHub-Signature");
        return enrolled
          ? new HttpResponse(null, { status: 204 })
          : unregistered();
      }),
    );
    const user = open();
    const restart = await screen.findByRole("button", { name: /^restart/i });

    await user.click(restart);
    await user.click(
      await screen.findByRole("button", { name: "Register browser" }),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: "Register browser" }),
      ).not.toBeInTheDocument(),
    );
    expect(enrolled).toMatchObject({
      data: "ssh-ed25519 AAAA",
      source: "browser",
    });
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    signature = null;
    await user.click(restart);
    await waitFor(() => expect(signature).not.toBeNull());
    const [fingerprint, at, nonce, signed] = String(signature).split(" ");
    expect(fingerprint).toBe("SHA256:mine");
    expect(Number(at)).toBeGreaterThan(0);
    expect(nonce).toHaveLength(36);
    expect(atob(signed)).toHaveLength(64);
  });

  it("says why a browser that cannot hold a key does nothing", async () => {
    serve([mockContainer()]);
    server.use(
      http.post("*/api/devices/d1/containers/aa/restart", unregistered),
    );
    const user = open();
    await user.click(await screen.findByRole("button", { name: /^restart/i }));

    expect(
      await screen.findByText(/can't hold an SSH key/),
    ).toBeInTheDocument();
  });
});
