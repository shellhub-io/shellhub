import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { PageSection } from "@/components/PageBlocks";
import { NavAnchor } from "@/components/NavAnchor";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";

const OPS = [
  { title: m.landing_fleet_keys_title, body: m.landing_fleet_keys_body },
  { title: m.landing_fleet_tags_title, body: m.landing_fleet_tags_body },
  {
    title: m.landing_fleet_automation_title,
    body: m.landing_fleet_automation_body,
  },
];

const OTHER_PLATFORMS = ["Docker", "Podman", "Snap", "WSL 2"];

/**
 * Landing section for the step after the bench: what changes when the device becomes a product
 * and a team runs the fleet, with where the agent runs as its closing part.
 */
export function Fleet() {
  const locale = useLocale();
  return (
    <PageSection
      eyebrow={m.landing_fleet_eyebrow({}, { locale })}
      title={
        <>
          {m.landing_fleet_title_before({}, { locale })}{" "}
          <span className="text-primary">
            {m.landing_fleet_title_accent({}, { locale })}
          </span>
        </>
      }
      lead={m.landing_fleet_lead({}, { locale })}
    >
      <div className="mt-12 grid border-t border-border md:grid-cols-3">
        {OPS.map((op, i) => (
          <div
            key={op.title({}, { locale: "en" })}
            className={cn(
              "pt-7 md:pr-8",
              i > 0 &&
                "border-border max-md:mt-7 max-md:border-t md:border-l md:pl-8",
            )}
          >
            <h3 className="text-lg font-semibold tracking-[-0.02em]">
              {op.title({}, { locale })}
            </h3>
            <p className="mt-2 text-sm leading-relaxed text-text-secondary">
              {op.body({}, { locale })}
            </p>
          </div>
        ))}
      </div>

      <div className="mt-16 grid gap-8 rounded-2xl border border-border bg-surface p-7 sm:p-9 lg:grid-cols-2 lg:gap-16">
        <div>
          <p
            data-markdown-skip
            className="mb-2.5 font-mono text-2xs font-semibold uppercase tracking-label text-text-muted"
          >
            {m.landing_platforms_eyebrow({}, { locale })}
          </p>
          <h3 className="text-balance text-[clamp(1.5rem,2.4vw,2rem)] font-bold leading-tight tracking-[-0.03em]">
            {m.landing_platforms_title_before({}, { locale })}{" "}
            <span className="text-primary">
              {m.landing_platforms_title_accent({}, { locale })}
            </span>
          </h3>
        </div>
        <div>
          <p className="text-pretty text-[16px] leading-relaxed text-text-secondary">
            {m.landing_platforms_container_before({}, { locale })}{" "}
            <span className="font-medium text-text-primary">
              {m.landing_platforms_container({}, { locale })}
            </span>{" "}
            {m.landing_platforms_systemd_before({}, { locale })}{" "}
            <span className="font-medium text-text-primary">
              {m.landing_platforms_systemd({}, { locale })}
            </span>{" "}
            {m.landing_platforms_firmware_before({}, { locale })}{" "}
            <span className="font-medium text-text-primary">
              {m.landing_platforms_firmware({}, { locale })}
            </span>{" "}
            {m.landing_platforms_firmware_after({}, { locale })}
          </p>
          <div className="mt-5 flex flex-wrap items-center gap-x-7 gap-y-3">
            <NavAnchor
              href="/product#connect"
              className="group inline-flex items-center gap-1.5 text-sm text-primary"
            >
              {m.landing_platforms_link({}, { locale })}
              <ArrowRightIcon
                className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5"
                strokeWidth={2}
                aria-hidden="true"
              />
            </NavAnchor>
            <span className="text-[13px] text-text-secondary">
              {OTHER_PLATFORMS.join(" · ")}
            </span>
          </div>
        </div>
      </div>
    </PageSection>
  );
}
