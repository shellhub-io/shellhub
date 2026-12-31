import { Reveal, ShimmerCard } from "@shellhub/design-system/components";
import { Card } from "@shellhub/design-system/primitives";
import type { ComponentType, SVGProps } from "react";

/**
 * Props of InfoCard. delay staggers a grid of them.
 */
export interface InfoCardProps {
  color: string;
  title: string;
  description: string;
  icon?: ComponentType<SVGProps<SVGSVGElement>>;
  delay?: number;
}

/**
 * A titled card with an icon tile and a description, revealed on scroll.
 */
export function InfoCard({
  color,
  title,
  description,
  icon: Icon,
  delay = 0,
}: InfoCardProps) {
  return (
    <Reveal delay={delay}>
      <ShimmerCard className="h-full">
        <Card hover className="p-6 h-full">
          <div
            className="w-10 h-10 rounded-lg flex items-center justify-center border mb-4"
            style={{
              background: `${color}15`,
              borderColor: `${color}25`,
            }}
          >
            {Icon && <Icon className="w-5 h-5" style={{ color }} />}
          </div>
          <h4 className="text-base font-semibold mb-2">{title}</h4>
          <p className="text-sm text-text-secondary leading-relaxed">
            {description}
          </p>
        </Card>
      </ShimmerCard>
    </Reveal>
  );
}
