import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useAuthStore } from "@/stores/authStore";
import { server } from "@/tests/msw";
import { seedAuthStore } from "@/tests/seedAuthStore";
import { openLogConnection } from "./logConnection";

const target = { deviceUid: "d1", containerId: "aa" };
const answer = (response: () => Response) =>
  server.use(http.get("*/api/devices/d1/containers/aa/logs", response));

function follow(tenant?: string) {
  const on = {
    output: vi.fn<(bytes: Uint8Array) => Promise<void>>(async () => {}),
    status: vi.fn(),
    reconnecting: vi.fn(),
    end: vi.fn(),
  };
  return { on, connection: openLogConnection({ ...target, tenant }, on) };
}

const line = (text: string) => new TextEncoder().encode(text);

beforeEach(() => seedAuthStore());

describe("openLogConnection", () => {
  it("carries what the container writes until it stops", async () => {
    answer(() => new HttpResponse("ready\nserving\n"));
    const { on } = follow();

    await vi.waitFor(() =>
      expect(on.end).toHaveBeenCalledWith({ reason: "stopped" }),
    );
    const written = on.output.mock.calls.map(([bytes]) =>
      new TextDecoder().decode(bytes),
    );
    expect(written.join("")).toBe("ready\nserving\n");
    expect(on.status.mock.calls).toEqual([["connected"], ["disconnected"]]);
  });

  it.each([
    {
      how: "the browser is not registered",
      response: () => HttpResponse.json({ message: "no" }, { status: 428 }),
      end: { reason: "unregistered" },
    },
    {
      how: "no policy allows it",
      response: () =>
        HttpResponse.json(
          { message: "no container policy covers it" },
          { status: 403 },
        ),
      end: { reason: "container", message: "No container policy covers it." },
    },
    {
      how: "the connection is lost",
      response: () => HttpResponse.error(),
      end: { reason: "interrupted" },
    },
    {
      how: "it breaks off midway",
      response: () =>
        new HttpResponse(
          new ReadableStream({
            start: (log) => log.enqueue(line("ready")),
            pull: (log) => log.error(new Error("cut")),
          }),
        ),
      end: { reason: "interrupted" },
    },
  ])("says why it ended when $how", async ({ response, end }) => {
    answer(response);
    const { on } = follow();

    await vi.waitFor(() => expect(on.end).toHaveBeenCalledWith(end));
  });

  it("waits for the terminal to take what it was given before reading more", async () => {
    let log: ReadableStreamDefaultController<Uint8Array> | undefined;
    answer(
      () =>
        new HttpResponse(
          new ReadableStream({
            start: (controller) => {
              log = controller;
              controller.enqueue(line("1"));
            },
          }),
        ),
    );
    const { on } = follow();
    const order: string[] = [];
    on.output.mockImplementation((bytes) => {
      const text = new TextDecoder().decode(bytes);
      order.push(`given ${text}`);
      if (text === "1") {
        log?.enqueue(line("2"));
        log?.close();
      }
      return new Promise((parsed) => {
        setTimeout(() => {
          order.push(`parsed ${text}`);
          parsed();
        }, 20);
      });
    });

    await vi.waitFor(() =>
      expect(on.end).toHaveBeenCalledWith({ reason: "stopped" }),
    );
    expect(order).toEqual(["given 1", "parsed 1", "given 2", "parsed 2"]);
  });

  it("waits for the container's namespace to be the active one", async () => {
    const askedIn: (string | null)[] = [];
    answer(() => {
      askedIn.push(useAuthStore.getState().tenant);
      return new HttpResponse("ready");
    });
    const { on } = follow("tenant-b");

    expect(on.reconnecting).toHaveBeenLastCalledWith("otherNamespace");

    useAuthStore.setState({ tenant: "tenant-b" });
    await vi.waitFor(() =>
      expect(on.end).toHaveBeenCalledWith({ reason: "stopped" }),
    );
    expect(on.reconnecting).toHaveBeenLastCalledWith(null);
    expect(askedIn).toEqual(["tenant-b"]);
  });

  it("lets go of the log when it is closed, and says nothing more", async () => {
    let released = false;
    answer(
      () =>
        new HttpResponse(
          new ReadableStream({
            start: (log) => log.enqueue(line("ready")),
            cancel: () => {
              released = true;
            },
          }),
        ),
    );
    const { on, connection } = follow();
    await vi.waitFor(() => expect(on.status).toHaveBeenCalledWith("connected"));

    connection.close(true);
    await vi.waitFor(() => expect(released).toBe(true));

    expect(on.end).not.toHaveBeenCalled();
  });
});
