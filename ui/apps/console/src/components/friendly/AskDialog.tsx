import { useId, type ReactNode } from "react";
import BaseDialog from "@/components/common/BaseDialog";

/**
 * A question of the friendly interface that needs an answer before going on: the question, children to
 * explain it, and actions as buttons side by side. On a phone it comes up from the bottom, only as
 * tall as it needs. onClose is called for Escape and the
 * backdrop; the caller also gives a button that leaves things as they are.
 */
export default function AskDialog({
  title,
  onClose,
  actions,
  children,
}: {
  title: string;
  onClose: () => void;
  actions: ReactNode;
  children: ReactNode;
}) {
  const titleId = useId();

  return (
    <BaseDialog
      open
      onClose={onClose}
      size="sm"
      aria-labelledby={titleId}
      className="friendly-ask-dialog max-sm:bottom-0 max-sm:top-auto max-sm:h-fit max-sm:max-h-[85dvh] max-sm:rounded-t-[26px] max-sm:pt-0"
    >
      <div className="p-7">
        <h2
          id={titleId}
          className="break-words text-2xl font-semibold leading-tight text-text-primary"
        >
          {title}
        </h2>
        <div className="mt-2 text-pretty text-text-secondary">{children}</div>
        <div className="mt-7 flex justify-end gap-2.5 max-sm:[&>button]:min-h-12 max-sm:[&>button]:flex-1">
          {actions}
        </div>
      </div>
    </BaseDialog>
  );
}
