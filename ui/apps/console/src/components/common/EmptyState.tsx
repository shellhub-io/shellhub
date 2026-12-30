import { cn } from "@shellhub/design-system/cn";
import { GlowOrbs } from "@shellhub/design-system/components";
import { IconBadge } from "@shellhub/design-system/primitives";
import { ReactNode, useId } from "react";
import Face from "@/components/friendly/Face";
import { useFriendly } from "@/stores/interfaceStore";

/**
 * The tone of an empty state: primary for nothing-here-yet, yellow for something-is-gated.
 */
export type EmptyStateAccent = "primary" | "yellow";

/**
 * One selling point listed under an empty state, for a feature the user has not set up yet.
 */
export interface EmptyStateFeature {
  icon: ReactNode;
  title: string;
  description: string;
}

/**
 * Props of EmptyState. It owns the full-bleed background and the centred card, so a caller
 * provides the words and not the layout.
 */
export interface EmptyStateProps {
  icon: ReactNode;
  overline: string;
  title: string;
  description: string;
  accent?: EmptyStateAccent;
  features?: EmptyStateFeature[];
  footnote?: ReactNode;
  children?: ReactNode;
}

interface AccentStyles {
  badge: string;
  icon: string;
  overline: string;
}

const ACCENT = {
  primary: {
    badge: "bg-primary/10 border-primary/20 shadow-primary/5",
    icon: "text-primary",
    overline: "text-primary/80",
  },
  yellow: {
    badge: "bg-accent-yellow/10 border-accent-yellow/20 shadow-accent-yellow/5",
    icon: "text-accent-yellow",
    overline: "text-accent-yellow/80",
  },
} satisfies Record<EmptyStateAccent, AccentStyles>;

/**
 * Full-page onboarding / empty / gated-feature splash: a centered card over a
 * full-bleed decorative background. Owns the full-bleed layout so call sites
 * only declare content. Render it as the sole content of a page (inside the
 * AppLayout `<main>`). The friendly interface puts its face in place of the icon and leaves the
 * overline and the background out.
 */
export default function EmptyState({
  icon,
  overline,
  title,
  description,
  accent = "primary",
  features,
  footnote,
  children,
}: EmptyStateProps) {
  const headingId = useId();
  const friendly = useFriendly();
  const styles = ACCENT[accent];
  const hasFeatures = !!features?.length;

  return (
    <section
      aria-labelledby={headingId}
      className="relative min-h-full flex items-center justify-center"
    >
      {!friendly && (
        <div
          aria-hidden="true"
          className="absolute inset-0 overflow-hidden pointer-events-none -mx-8 -mt-8 -mb-4"
        >
          <GlowOrbs
            preset="ambient"
            tone={accent === "yellow" ? "warning" : "brand"}
          />
          <div className="absolute inset-0 grid-bg opacity-30" />
        </div>
      )}

      <div className="w-full max-w-3xl px-4 py-6 animate-fade-in">
        <div className="text-center mb-10">
          {friendly ? (
            <div className="mb-5 flex justify-center">
              <Face mood={accent === "yellow" ? "wait" : "ok"} size={84} />
            </div>
          ) : (
            <>
              <div
                aria-hidden="true"
                className={cn(
                  "w-16 h-16 rounded-2xl border flex items-center justify-center mx-auto mb-6 shadow-lg",
                  styles.badge,
                  styles.icon,
                )}
              >
                {icon}
              </div>
              <span
                className={cn(
                  "inline-block text-2xs font-mono font-semibold uppercase tracking-wide mb-2",
                  styles.overline,
                )}
              >
                {overline}
              </span>
            </>
          )}
          <h1
            id={headingId}
            className="text-3xl font-bold text-text-primary mb-3"
          >
            {title}
          </h1>
          <p className="text-sm text-text-muted max-w-md mx-auto leading-relaxed">
            {description}
          </p>
        </div>

        {features?.length ? (
          <ul className="grid grid-cols-1 md:grid-cols-3 gap-4 mb-10">
            {features.map((feature, idx) => (
              <li
                key={feature.title}
                className="bg-card/60 border border-border rounded-xl p-5 text-center animate-slide-up"
                style={{ animationDelay: `${150 + idx * 100}ms` }}
              >
                <IconBadge
                  aria-hidden="true"
                  size="md"
                  color="primary"
                  className="mx-auto mb-3"
                >
                  {feature.icon}
                </IconBadge>
                <h2 className="text-sm font-semibold text-text-primary mb-1">
                  {feature.title}
                </h2>
                <p className="text-xs text-text-muted leading-relaxed text-balance">
                  {feature.description}
                </p>
              </li>
            ))}
          </ul>
        ) : null}

        <div
          className="text-center animate-slide-up"
          style={{ animationDelay: hasFeatures ? "450ms" : "200ms" }}
        >
          {children}
          {footnote != null ? (
            <p className="mt-4 text-2xs text-text-muted">{footnote}</p>
          ) : null}
        </div>
      </div>
    </section>
  );
}
