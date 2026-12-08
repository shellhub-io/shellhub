/**
 * The "or" rule between the identity provider buttons and the password form.
 */
export default function OrDivider() {
  return (
    <div className="flex items-center gap-3 my-2">
      <div className="flex-1 h-px bg-border" />
      <span className="text-2xs font-mono text-text-muted uppercase tracking-label">
        or
      </span>
      <div className="flex-1 h-px bg-border" />
    </div>
  );
}
