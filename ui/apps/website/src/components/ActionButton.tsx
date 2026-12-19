import type { ReactNode } from "react";
import { Button, type ButtonSize } from "@shellhub/design-system/primitives";
import { ArrowRight } from "@/components";
import { useLocale } from "@/components/useLocale";
import { localeHref } from "@/lib/locale";

/**
 * A call to action, discriminated on where it goes: to is a path on this site, href is a full
 * address, which external marks as leaving it. Both render as a plain anchor, since every page is
 * a static file. The never members stop a caller supplying both, where to would win and the href
 * would be dropped.
 */
export type CTAAction =
  | { label: string; to: string; href?: never; external?: never }
  | { label: string; href: string; to?: never; external?: boolean };

/**
 * Props of ActionButton. Leaving glow and iconRight undefined is not the same as setting them
 * false: a primary action defaults both on, and passing the value explicitly is how a caller
 * turns them off.
 */
export interface ActionButtonProps {
  action: CTAAction;
  variant?: "primary" | "outline" | "ghost";
  size?: ButtonSize;
  glow?: boolean;
  icon?: ReactNode;
  iconRight?: ReactNode;
  fullWidth?: boolean;
  className?: string;
}

/**
 * Renders a CTAAction as a button inside a plain anchor. An external href is opened in a new tab
 * with rel=noreferrer. A to is written for the English site and links to the page in the
 * language being rendered where one exists.
 */
export function ActionButton({
  action,
  variant = "primary",
  size = "xl",
  glow,
  icon,
  iconRight,
  fullWidth = false,
  className,
}: ActionButtonProps) {
  const locale = useLocale();
  const isPrimary = variant === "primary";
  const resolvedGlow = glow ?? (isPrimary ? true : undefined);
  const resolvedIconRight =
    iconRight !== undefined ? (
      iconRight
    ) : isPrimary ? (
      <ArrowRight />
    ) : undefined;

  const shared = {
    variant,
    size,
    glow: resolvedGlow,
    icon,
    iconRight: resolvedIconRight,
    fullWidth,
    className,
    children: action.label,
  };

  if (action.to) {
    return <Button as="a" href={localeHref(action.to, locale)} {...shared} />;
  }

  return (
    <Button
      as="a"
      href={action.href}
      {...shared}
      {...(action.external && {
        target: "_blank",
        rel: "noopener noreferrer",
      })}
    />
  );
}
