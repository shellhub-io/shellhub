/**
 * isInert reports whether element sits inside an inert subtree. Testing Library queries do not
 * look at inert, so a test that checks what a user can reach asks this instead.
 */
export function isInert(element: Element): boolean {
  return element.closest("[inert]") !== null;
}
