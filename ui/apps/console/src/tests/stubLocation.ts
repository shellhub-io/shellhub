/**
 * Replaces window.location with a copy of it whose members in stubs are replaced, for a test that
 * asserts a navigation jsdom cannot perform. Returns the function that puts the real location back;
 * call it in a finally or an afterEach, or the stub leaks into the next test.
 */
export function stubLocation(stubs: Partial<Location>): () => void {
  const original = window.location;
  Object.defineProperty(window, "location", {
    writable: true,
    // eslint-disable-next-line typescript/no-misused-spread -- jsdom makes every Location member an own property, so the copy keeps them all
    value: { ...original, ...stubs },
  });
  return () => {
    Object.defineProperty(window, "location", {
      writable: true,
      value: original,
    });
  };
}
