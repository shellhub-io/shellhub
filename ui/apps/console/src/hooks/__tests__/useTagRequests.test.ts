import { describe, it, expect } from "vitest";
import { http, HttpResponse } from "msw";
import { server } from "@/tests/msw";
import { ensureTag } from "../useTagRequests";

function recordCreates(status: number) {
  const created: string[] = [];
  server.use(
    http.post("*/api/tags", async ({ request }) => {
      const body = (await request.json()) as { name: string };
      created.push(body.name);
      return HttpResponse.json({ message: "" }, { status });
    }),
  );
  return created;
}

describe("ensureTag", () => {
  it("creates a tag the namespace may not have", async () => {
    const created = recordCreates(200);

    await ensureTag("serial");

    expect(created).toEqual(["serial"]);
  });

  it("goes on when the tag already exists", async () => {
    const created = recordCreates(409);

    await expect(ensureTag("serial")).resolves.toBeUndefined();
    expect(created).toEqual(["serial"]);
  });

  it("rethrows any other failure", async () => {
    recordCreates(403);

    await expect(ensureTag("serial")).rejects.toBeDefined();
  });

  it("leaves a name over 64 characters to the push, since only an existing tag can hold it", async () => {
    const created = recordCreates(400);

    await ensureTag("l".repeat(70));

    expect(created).toEqual([]);
  });
});
