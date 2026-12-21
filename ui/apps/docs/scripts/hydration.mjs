export const hydrationMessage =
  "The docs render React to static HTML; a client:* directive would ship an island to hydrate";

export function isHydrationDirective(name) {
  return name.startsWith("client:");
}

function jsxAttributeName(name) {
  return name.type === "JSXNamespacedName"
    ? `${name.namespace.name}:${name.name.name}`
    : name.name;
}

export function* jsxHydrationAttributes(node) {
  if (Array.isArray(node)) {
    for (const child of node) yield* jsxHydrationAttributes(child);
    return;
  }
  if (node === null || typeof node !== "object") return;
  if (node.type === "JSXAttribute") {
    const name = jsxAttributeName(node.name);
    if (isHydrationDirective(name)) yield { name, node };
  }
  for (const child of Object.values(node)) yield* jsxHydrationAttributes(child);
}
