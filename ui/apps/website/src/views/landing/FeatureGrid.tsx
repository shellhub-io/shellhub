import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { C } from "@shellhub/design-system/constants";
import IconBrowser from "~icons/ph/browser-duotone";
import IconCube from "~icons/ph/cube-duotone";
import IconFileArrowUp from "~icons/ph/file-arrow-up-duotone";
import IconFilmReel from "~icons/ph/film-reel-duotone";
import IconFingerprint from "~icons/ph/fingerprint-duotone";
import IconIdentificationBadge from "~icons/ph/identification-badge-duotone";
import IconLink from "~icons/ph/link-duotone";
import IconShieldCheck from "~icons/ph/shield-check-duotone";
import IconTerminalWindow from "~icons/ph/terminal-window-duotone";
import { Section, InfoCard } from "@/components";
import { NavAnchor } from "@/components/NavAnchor";
import { SectionIntro } from "@/components/SectionIntro";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";

const FEATURES = [
  {
    icon: IconTerminalWindow,
    title: m.landing_feature_ssh_title,
    desc: m.landing_feature_ssh_desc,
  },
  {
    icon: IconBrowser,
    title: m.landing_feature_web_title,
    desc: m.landing_feature_web_desc,
  },
  {
    icon: IconShieldCheck,
    title: m.landing_feature_policies_title,
    desc: m.landing_feature_policies_desc,
  },
  {
    icon: IconFingerprint,
    title: m.landing_feature_identities_title,
    desc: m.landing_feature_identities_desc,
  },
  {
    icon: IconFilmReel,
    title: m.landing_feature_recording_title,
    desc: m.landing_feature_recording_desc,
  },
  {
    icon: IconFileArrowUp,
    title: m.landing_feature_scp_title,
    desc: m.landing_feature_scp_desc,
  },
  {
    icon: IconCube,
    title: m.landing_feature_container_title,
    desc: m.landing_feature_container_desc,
  },
  {
    icon: IconLink,
    title: m.landing_feature_endpoints_title,
    desc: m.landing_feature_endpoints_desc,
  },
  {
    icon: IconIdentificationBadge,
    title: m.landing_feature_mfa_title,
    desc: m.landing_feature_mfa_desc,
  },
];

/**
 * Landing section: the feature grid, three across. A feature that is not in every edition says
 * which editions have it, so the page never promises Community something it lacks.
 */
export function FeatureGrid() {
  const locale = useLocale();
  return (
    <Section>
      <SectionIntro
        eyebrow={m.landing_features_eyebrow({}, { locale })}
        title={m.landing_features_title({}, { locale })}
      />

      <div className="mt-12 grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {FEATURES.map((f, i) => (
          <InfoCard
            key={f.title({}, { locale: "en" })}
            icon={f.icon}
            color={C.primary}
            title={f.title({}, { locale })}
            description={f.desc({}, { locale })}
            delay={(i % 3) * 0.06}
          />
        ))}
      </div>

      <NavAnchor
        href="/product"
        className="group mt-8 inline-flex items-center gap-1.5 text-sm text-primary"
      >
        {m.landing_features_link({}, { locale })}
        <ArrowRightIcon
          className="size-3.5 transition-transform group-hover:translate-x-0.5"
          strokeWidth={2}
          aria-hidden="true"
        />
      </NavAnchor>
    </Section>
  );
}
