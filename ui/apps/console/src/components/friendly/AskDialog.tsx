import { useId, type ReactNode, type SubmitEvent } from "react";
import BaseDialog from "@/components/common/BaseDialog";

function Body({
  onSubmit,
  className,
  children,
}: {
  onSubmit?: (event: SubmitEvent) => void;
  className: string;
  children: ReactNode;
}) {
  return onSubmit ? (
    <form onSubmit={onSubmit} className={className}>
      {children}
    </form>
  ) : (
    <div className={className}>{children}</div>
  );
}

/**
 * A question of the friendly interface that needs an answer before going on: the question, children to
 * explain it, and actions as buttons side by side. With form the body is one, which Enter submits, and wide makes room for a command to copy. On a phone it comes up from the bottom, only as
 * tall as it needs. onClose is called for Escape and the
 * backdrop; the caller also gives a button that leaves things as they are.
 */
export default function AskDialog({
  title,
  onClose,
  form,
  wide = false,
  actions,
  children,
}: {
  title: string;
  onClose: () => void;
  form?: (event: SubmitEvent) => void;
  wide?: boolean;
  actions: ReactNode;
  children: ReactNode;
}) {
  const titleId = useId();

  return (
    <BaseDialog
      open
      onClose={onClose}
      size={wide ? "md" : "sm"}
      aria-labelledby={titleId}
      className="friendly-ask-dialog max-sm:bottom-0 max-sm:top-auto max-sm:h-fit max-sm:max-h-[85dvh] max-sm:rounded-t-[26px] max-sm:pt-0"
    >
      <Body onSubmit={form} className="p-7">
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
      </Body>
    </BaseDialog>
  );
}
