/** The key and the value of a label written key=value. The value may hold more equals signs. */
export function parseLabel(label: string): [key: string, value: string] {
  const [key, ...value] = label.split("=");
  return [key, value.join("=")];
}

/** A label's key and value as key=value, which parseLabel reads back. */
export function formatLabel([key, value]: [key: string, value: string]) {
  return `${key}=${value}`;
}
