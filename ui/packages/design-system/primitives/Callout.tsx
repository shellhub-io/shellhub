import type { ComponentType, SVGProps, ReactNode } from "react";
import {
  ExclamationCircleIcon,
  CheckCircleIcon,
  ExclamationTriangleIcon,
  InformationCircleIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { IconButton } from "./IconButton";
import { cn } from "./cn";

/**
 * What the callout is for. Each variant fixes its own icon, role and aria-live, so an error
 * interrupts a screen reader and a success waits its turn.
 */
export type CalloutVariant = "error" | "success" | "warning" | "info";

type VariantConfig = {
  bg: string;
  border: string;
  text: string;
  Icon: ComponentType<SVGProps<SVGSVGElement>>;
  role: "alert" | "status";
  ariaLive: "assertive" | "polite";
};

const VARIANTS: Record<CalloutVariant, VariantConfig> = {
  error: {
    bg: "bg-accent-red/8",
    border: "border-accent-red/20",
    text: "text-accent-red",
    Icon: ExclamationCircleIcon,
    role: "alert",
    ariaLive: "assertive",
  },
  success: {
    bg: "bg-accent-green/8",
    border: "border-accent-green/20",
    text: "text-accent-green",
    Icon: CheckCircleIcon,
    role: "status",
    ariaLive: "polite",
  },
  warning: {
    bg: "bg-accent-yellow/8",
    border: "border-accent-yellow/20",
    text: "text-accent-yellow",
    Icon: ExclamationTriangleIcon,
    role: "alert",
    ariaLive: "assertive",
  },
  info: {
    bg: "bg-accent-blue/8",
    border: "border-accent-blue/20",
    text: "text-accent-blue",
    Icon: InformationCircleIcon,
    role: "status",
    ariaLive: "polite",
  },
};

/**
 * Props of Callout.
 */
export interface CalloutProps {
  variant: CalloutVariant;

  children: ReactNode;

  onDismiss?: () => void;

  className?: string;
}

/**
 * Inline message about the screen it sits on. Dismissal is the parent's: onDismiss renders the
 * close button but the callout does not hide itself.
 */
export function Callout({
  variant,
  children,
  onDismiss,
  className,
}: CalloutProps) {
  const { bg, border, text, Icon, role, ariaLive } = VARIANTS[variant];

  return (
    <div
      role={role}
      aria-live={ariaLive}
      className={cn(
        "flex items-start gap-2 border px-3.5 py-2.5 rounded-md text-xs font-sans animate-slide-down",
        bg,
        border,
        text,
        className,
      )}
    >
      <Icon className="w-3.5 h-3.5 shrink-0 mt-px" strokeWidth={2} />
      <span className="flex-1 min-w-0">{children}</span>
      {onDismiss && (
        <IconButton
          size="sm"
          aria-label="Dismiss"
          onClick={onDismiss}
          className="ml-1 shrink-0 -mr-0.5 -my-0.5"
        >
          <XMarkIcon className="w-3 h-3" strokeWidth={2} />
        </IconButton>
      )}
    </div>
  );
}
