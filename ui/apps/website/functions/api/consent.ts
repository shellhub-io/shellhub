import { parseConsentRecord } from "@/lib/consentRecord";

interface D1Statement {
  bind(...values: unknown[]): D1Statement;
}

interface Env {
  CONSENTS: {
    prepare(sql: string): D1Statement;
    batch(statements: D1Statement[]): Promise<unknown>;
  };
}

interface Context {
  request: Request;
  env: Env;
}

const maxBodyBytes = 1024;

/**
 * onRequestPost stores the cookie choice in the request body as one row of the consents table and
 * answers 204. In the same batch it deletes every row recorded more than five years ago, the
 * retention the privacy policy states. It answers 413 for a body over 1 KiB, 400 for one that is
 * not a ConsentRecord, and lets a database error surface as a 500, so a failed write shows in the
 * Pages logs. A body whose Content-Length is over the limit is refused before it is read. The table
 * is the one consents.sql creates.
 */
export async function onRequestPost({
  request,
  env,
}: Context): Promise<Response> {
  const declaredBytes = Number(request.headers.get("content-length") ?? 0);
  if (declaredBytes > maxBodyBytes) return new Response(null, { status: 413 });

  const text = await request.text();
  if (new TextEncoder().encode(text).length > maxBodyBytes) {
    return new Response(null, { status: 413 });
  }

  let body: unknown;
  try {
    body = JSON.parse(text);
  } catch {
    return new Response(null, { status: 400 });
  }

  const record = parseConsentRecord(body);
  if (!record) return new Response(null, { status: 400 });

  await env.CONSENTS.batch([
    env.CONSENTS.prepare(
      "INSERT INTO consents (consent_id, categories, revision, language, page) VALUES (?, ?, ?, ?, ?)",
    ).bind(
      record.consent_id,
      JSON.stringify(record.categories),
      record.revision,
      record.language,
      record.page,
    ),
    env.CONSENTS.prepare(
      "DELETE FROM consents WHERE recorded_at < strftime('%Y-%m-%dT%H:%M:%fZ', 'now', '-5 years')",
    ),
  ]);

  return new Response(null, { status: 204 });
}
