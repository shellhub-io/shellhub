import {
  Button,
  Callout,
  type ButtonVariant,
  type Palette,
} from "@shellhub/design-system/primitives";
import { ReactNode, useEffect, useId, useRef, useState } from "react";
import { apiErrorMessage } from "@/api/errors";
import { useResetOnOpen } from "@/hooks/useResetOnOpen";
import BaseDialog from "./BaseDialog";
import DialogHeader from "./DialogHeader";

interface ConfirmDialogProps {
  open: boolean;

  onClose: () => void;

  onConfirm: () => Promise<void> | void;

  icon: ReactNode;

  title: string;

  description: ReactNode;

  confirmLabel?: string;

  cancelLabel?: string;

  variant?: Variant;

  confirmDisabled?: boolean;

  children?: ReactNode;

  errorMessage?: string | null;
}

type Variant = "primary" | "danger" | "success" | "warning";

const VARIANT_STYLE: Record<Variant, { button: ButtonVariant; icon: Palette }> =
  {
    primary: { button: "primary", icon: "primary" },
    danger: { button: "destructive", icon: "red" },
    success: { button: "success", icon: "green" },
    warning: { button: "warning", icon: "yellow" },
  };

/**
 * A yes/no confirmation. The variant colours both the icon and the confirm button, so the gravity
 * reads before the text does. onConfirm may be async: the dialog stays open and busy until it
 * settles, so a slow action cannot be triggered twice. errorMessage shows whenever it is non-empty.
 * While it is empty or unset and onConfirm rejects, the dialog stays open and shows the message
 * apiErrorMessage gives for the rejection; the next confirm, or opening the dialog again, clears
 * that message. A rejection that settles after the dialog closed is ignored.
 */
export default function ConfirmDialog({
  open,
  onClose,
  onConfirm,
  icon,
  title,
  description,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  variant = "danger",
  confirmDisabled,
  children,
  errorMessage,
}: ConfirmDialogProps) {
  const [confirming, setConfirming] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const attempt = useRef(0);
  const autoId = useId();
  const titleId = `confirm-dialog-title-${autoId}`;
  const descriptionId = `confirm-dialog-description-${autoId}`;

  useResetOnOpen(open, () => {
    setConfirming(false);
    setFailure(null);
  });

  useEffect(() => {
    if (!open) attempt.current += 1;
  }, [open]);

  const handleConfirm = () => {
    attempt.current += 1;
    const thisAttempt = attempt.current;
    const stillCurrent = () => attempt.current === thisAttempt;
    setConfirming(true);
    setFailure(null);
    void Promise.resolve(onConfirm())
      .catch((err: unknown) => {
        if (stillCurrent()) setFailure(apiErrorMessage(err));
      })
      .finally(() => {
        if (stillCurrent()) setConfirming(false);
      });
  };

  const style = VARIANT_STYLE[variant];
  const shownError = errorMessage || failure;

  return (
    <BaseDialog
      open={open}
      onClose={onClose}
      size="sm"
      aria-labelledby={titleId}
      aria-describedby={descriptionId}
    >
      <DialogHeader
        icon={icon}
        iconColor={style.icon}
        title={title}
        description={description}
        titleId={titleId}
        descriptionId={descriptionId}
        onClose={onClose}
      />
      {(children || shownError) && (
        <div className="px-6 pb-6 space-y-4">
          {children}
          {shownError && <Callout variant="error">{shownError}</Callout>}
        </div>
      )}
      <div className="flex justify-end gap-2 px-6 py-4 border-t border-border">
        <Button variant="ghost" onClick={onClose}>
          {cancelLabel}
        </Button>
        <Button
          variant={style.button}
          disabled={confirmDisabled}
          loading={confirming}
          onClick={handleConfirm}
        >
          {confirmLabel}
        </Button>
      </div>
    </BaseDialog>
  );
}
