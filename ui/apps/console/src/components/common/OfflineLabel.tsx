/**
 * The "Offline" label that stands in for a row's Connect button when its target is offline. Its
 * box is as tall as a small Button's.
 */
export default function OfflineLabel() {
  return (
    <span className="inline-flex items-center py-1.5 border border-transparent text-2xs leading-4 text-text-muted/30 font-mono">
      Offline
    </span>
  );
}
