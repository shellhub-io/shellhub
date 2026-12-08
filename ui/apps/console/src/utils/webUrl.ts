/**
 * Whether url is an absolute http or https URL, one the browser may be sent to and a provider may
 * be reached at. A URL a provider supplied can carry any scheme, and a javascript: one would run
 * as script on the console's origin.
 */
export function isWebUrl(url: string): boolean {
  try {
    const { protocol } = new URL(url);
    return protocol === "http:" || protocol === "https:";
  } catch {
    return false;
  }
}
