const MB = 1024 * 1024;
const GB = 1024 * MB;

/**
 * A size in bytes as a person reads it: whole kilobytes below a megabyte, whole megabytes below a
 * gigabyte, and gigabytes to one decimal above.
 */
export function formatBytes(bytes: number): string {
  if (bytes >= GB) return `${Number((bytes / GB).toFixed(1))} GB`;
  return bytes >= MB
    ? `${Math.round(bytes / MB)} MB`
    : `${Math.round(bytes / 1024)} KB`;
}
