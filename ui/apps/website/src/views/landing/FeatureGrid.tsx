import { ArrowRightIcon } from "@heroicons/react/24/outline";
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
import { SectionIntro } from "@/components/SectionIntro";
import { C } from "@shellhub/design-system/constants";

const FEATURES = [
  {
    icon: IconTerminalWindow,
    title: "Native SSH",
    desc: "Use the SSH client you already have. No plugin, no wrapper, no proprietary protocol.",
  },
  {
    icon: IconBrowser,
    title: "Web terminal",
    desc: "Open a shell on any device from the browser, with nothing installed on your machine.",
  },
  {
    icon: IconShieldCheck,
    title: "Access policies",
    desc: "Default deny. Grant members, roles or API keys a set of devices, down to the unix login.",
  },
  {
    icon: IconFingerprint,
    title: "SSH identities",
    desc: "Every key belongs to a person or an API key. A new key gets in only after its owner adds it to their identities.",
  },
  {
    icon: IconFilmReel,
    title: "Session recording",
    desc: "Replay what happened in a session. Cloud and Enterprise record every interactive session on the server.",
  },
  {
    icon: IconFileArrowUp,
    title: "SCP and SFTP",
    desc: "Move files to and from remote devices with the tools you already script against.",
  },
  {
    icon: IconCube,
    title: "Container access",
    desc: "SSH straight into containers running on remote hosts. No docker exec on the host.",
  },
  {
    icon: IconLink,
    title: "Web endpoints",
    desc: "Reach an HTTP service on a device at a URL, without opening a port. Cloud and Enterprise.",
  },
  {
    icon: IconIdentificationBadge,
    title: "MFA and single sign-on",
    desc: "TOTP for console logins on Cloud and Enterprise, SAML single sign-on on Enterprise.",
  },
];

/**
 * Landing section: the feature grid, three across. A feature that is not in every edition says
 * which editions have it, so the page never promises Community something it lacks.
 */
export function FeatureGrid() {
  return (
    <Section>
      <SectionIntro
        eyebrow="Features"
        title="Everything you need to manage remote devices."
      />

      <div className="mt-12 grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-4">
        {FEATURES.map((f, i) => (
          <InfoCard
            key={f.title}
            icon={f.icon}
            color={C.primary}
            title={f.title}
            description={f.desc}
            delay={(i % 3) * 0.06}
          />
        ))}
      </div>

      <a
        href="/product"
        className="group mt-8 inline-flex items-center gap-1.5 text-sm text-primary"
      >
        See all features
        <ArrowRightIcon
          className="size-3.5 transition-transform group-hover:translate-x-0.5"
          strokeWidth={2}
          aria-hidden="true"
        />
      </a>
    </Section>
  );
}
