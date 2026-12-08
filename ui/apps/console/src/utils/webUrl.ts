/**
 * Whether url, resolved against the console's origin, is an http or https URL the browser may be
 * sent to. A URL a provider supplied can carry any scheme, and a javascript: one would run as
 * script on the console's origin.
 */
export function isWebUrl(url: string): boolean {
  try {
    const { protocol } = new URL(url, window.location.origin);
    return protocol === "http:" || protocol === "https:";
  } catch {
    return false;
  }
}
