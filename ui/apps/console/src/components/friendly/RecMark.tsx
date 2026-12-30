/**
 * The REC mark over a terminal in its own colours. The letters take the terminal's text colour, so
 * they read on any theme, and only the dot takes its red. label says in full what it means, as a
 * tooltip and to screen readers.
 */
export default function RecMark({ label }: { label: string }) {
  return (
    <span
      title={label}
      className="inline-flex shrink-0 items-center gap-1.5 px-1 text-sm font-bold tracking-wider"
    >
      <span
        aria-hidden="true"
        className="size-2.5 rounded-full bg-[var(--cast-alarm)] motion-safe:animate-pulse-subtle"
      />
      <span aria-hidden="true">REC</span>
      <span className="sr-only">{label}</span>
    </span>
  );
}
