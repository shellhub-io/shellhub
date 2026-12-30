import type { ReactNode } from "react";

/**
 * One question of a friendly form: the question as the name of its group of controls, a hint under
 * it, and the controls.
 */
export default function Question({
  title,
  hint,
  children,
}: {
  title: string;
  hint?: ReactNode;
  children: ReactNode;
}) {
  return (
    <fieldset className="min-w-0">
      <legend className="font-[family-name:var(--f-head)] text-xl font-semibold text-text-primary">
        {title}
      </legend>
      {hint && <p className="mt-0.5 text-sm text-text-secondary">{hint}</p>}
      <div className="mt-3">{children}</div>
    </fieldset>
  );
}
