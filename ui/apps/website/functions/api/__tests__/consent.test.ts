import { describe, expect, it, vi } from "vitest";
import { onRequestPost } from "../consent";

const record = {
  consent_id: "0b6c3c8e-7f0a-4d6e-9a51-2f4c9d1e8a77",
  categories: ["analytics"],
  revision: 1,
  language: "en",
  page: "/pricing",
};

function fakeDatabase() {
  const statements: { sql: string; values: unknown[] }[] = [];
  const batch = vi.fn(async () => []);
  const prepare = (sql: string) => {
    const statement = {
      sql,
      values: [] as unknown[],
      bind(...values: unknown[]) {
        statement.values = values;
        return statement;
      },
    };
    statements.push(statement);
    return statement;
  };
  return { env: { CONSENTS: { prepare, batch } }, batch, statements };
}

function post(body: string, headers: Record<string, string> = {}) {
  return new Request("https://shellhub.io/api/consent", {
    method: "POST",
    body,
    headers,
  });
}

describe("onRequestPost", () => {
  it("stores the record and purges rows older than five years in one batch", async () => {
    const db = fakeDatabase();

    const response = await onRequestPost({
      request: post(JSON.stringify(record)),
      env: db.env,
    });

    expect(response.status).toBe(204);
    expect(db.batch).toHaveBeenCalledTimes(1);
    expect(db.statements.map((s) => s.values)).toEqual([
      [record.consent_id, '["analytics"]', 1, "en", "/pricing"],
      [],
    ]);
    expect(db.statements[0]?.sql).toMatch(/^INSERT INTO consents/);
    expect(db.statements[1]?.sql).toContain("'-5 years'");
  });

  it.each([
    ["a declared length over 1 KiB", "{}", { "content-length": "2000" }, 413],
    ["a body over 1 KiB", "a".repeat(1025), {}, 413],
    ["a body that is not JSON", "{", {}, 400],
    [
      "a body that is not a record",
      JSON.stringify({ ...record, page: "x" }),
      {},
      400,
    ],
  ])(
    "answers %s with %i and stores nothing",
    async (_, body, headers, status) => {
      const db = fakeDatabase();

      const response = await onRequestPost({
        request: post(body, headers),
        env: db.env,
      });

      expect(response.status).toBe(status);
      expect(db.batch).not.toHaveBeenCalled();
    },
  );
});
