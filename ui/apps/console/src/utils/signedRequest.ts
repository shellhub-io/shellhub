import type { BrowserKey } from "./browserKey";

/** The header the server reads a signature from, on the requests needsSignature picks. */
export const SIGNATURE_HEADER = "X-ShellHub-Signature";

const SIGNED_PATHS = /^\/api\/devices\/[^/]+\/containers\/.+$/;

/** Whether the server wants the request signed with this browser's SSH key. */
export function needsSignature(request: Request): boolean {
  return SIGNED_PATHS.test(new URL(request.url).pathname);
}

/**
 * The value of SIGNATURE_HEADER for the request, which the server accepts once and within five
 * minutes of now, in Unix milliseconds. nonce must be new for each request, so that two equal ones sent
 * together both pass.
 */
export async function requestSignature(
  { method, url }: Request,
  key: BrowserKey,
  now: number,
  nonce: string,
): Promise<string> {
  const { pathname, search } = new URL(url);
  const text = [
    "shellhub-request-v1",
    method,
    pathname + search,
    now,
    nonce,
  ].join("\n");
  const signature = await crypto.subtle.sign(
    { name: "Ed25519" },
    key.privateKey,
    new TextEncoder().encode(text),
  );

  return `${key.fingerprint} ${now} ${nonce} ${Buffer.from(signature).toString("base64")}`;
}
