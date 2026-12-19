import { GlowOrbs } from "@shellhub/design-system/components";
import { useRef, useState } from "react";
import { TextLink } from "@/components/TextLink";
import { useLocale } from "@/components/useLocale";
import { selfHostCommunity } from "@/links";
import { m } from "@/paraglide/messages";
import { Globe, type GlobeLogin } from "./globe/Globe";
import { LandingActions } from "./LandingActions";
import { LoginFeed } from "./LoginFeed";

const EARLIER_LOGINS: readonly (GlobeLogin & { id: number })[] = [
  {
    id: 0,
    who: "Kenji",
    kind: "person",
    session: "shell",
    login: "root",
    hostname: "edge-gateway-01",
    refused: false,
  },
  {
    id: 1,
    who: "fleet-update",
    kind: "automation",
    noun: "playbook",
    session: "exec",
    login: "ops",
    hostname: "kiosk-mx-07",
    refused: false,
  },
];

const SEGMENTS = [
  m.landing_segment_iiot,
  m.landing_segment_energy,
  m.landing_segment_retail,
  m.landing_segment_robotics,
  m.landing_segment_telecom,
  m.landing_segment_oem,
];

/**
 * Landing hero: the pitch centered over the horizon of a turning globe that fills the section,
 * with the globe's ShellHub mark above it and the latest logins told under the headline, Cloud
 * first and a demo request second, a line under them that offers the open-source Community
 * edition after Cloud, and the kinds of fleet the product is built for underneath.
 */
export function Hero() {
  const locale = useLocale();
  const headline = useRef<HTMLHeadingElement>(null);
  const hub = useRef<HTMLDivElement>(null);
  const [feed, setFeed] = useState({ logins: EARLIER_LOGINS, skip: 1 });
  const nextId = useRef(EARLIER_LOGINS.length);
  const addLogin = (login: GlobeLogin) =>
    setFeed((prev) => ({
      logins: [{ ...login, id: nextId.current++ }, ...prev.logins].slice(0, 4),
      skip: 0,
    }));
  return (
    <section className="relative flex min-h-[100svh] flex-col overflow-hidden">
      <GlowOrbs preset="hero" />
      <Globe
        className="absolute inset-0"
        horizonBelow={headline}
        hubAt={hub}
        onLogin={addLogin}
      />
      <div className="relative z-raised mx-auto flex w-full max-w-7xl flex-1 flex-col items-center px-8 pb-16 pt-24 text-center">
        <div ref={hub} aria-hidden="true" className="h-16 w-16" />
        <h1
          ref={headline}
          className="mb-7 mt-4 max-w-[18ch] text-balance text-[clamp(2.2rem,3.6vw,4rem)] font-bold leading-[1.04] tracking-[-0.035em] [text-shadow:0_1px_8px_rgba(0,0,0,.5)] animate-fade-in"
          style={{ animationDelay: "100ms" }}
        >
          <span className="text-primary">
            {m.landing_headline_accent({}, { locale })}
          </span>{" "}
          {m.landing_headline_rest({}, { locale })}
        </h1>

        <LoginFeed logins={feed.logins} skip={feed.skip} className="mb-5" />

        <p
          className="mb-6 max-w-[34rem] text-pretty text-base leading-relaxed [text-shadow:0_1px_12px_rgba(0,0,0,.6)] animate-fade-in sm:text-lg"
          style={{ animationDelay: "200ms" }}
        >
          {m.landing_lead({}, { locale })}
        </p>

        <LandingActions
          className="animate-fade-in"
          style={{ animationDelay: "300ms" }}
        />

        <p
          className="mt-5 text-sm text-text-secondary [text-shadow:0_1px_12px_rgba(0,0,0,.8)] animate-fade-in"
          style={{ animationDelay: "400ms" }}
        >
          {m.landing_free_before({}, { locale })}{" "}
          <TextLink href={selfHostCommunity.href}>
            {m.landing_free_link({}, { locale })}
          </TextLink>{" "}
          {m.landing_free_after({}, { locale })}
        </p>
      </div>

      <div className="relative z-raised flex flex-wrap items-center justify-center gap-x-9 gap-y-3 border-t border-white/5 bg-background/90 px-8 py-6 text-sm text-text-muted backdrop-blur-sm">
        <span
          data-markdown-skip
          className="basis-full text-center font-mono text-2xs font-semibold uppercase tracking-label text-primary sm:basis-auto"
        >
          {m.landing_built_for({}, { locale })}
        </span>
        <div className="grid grid-cols-2 gap-x-6 gap-y-2 sm:flex sm:flex-wrap sm:justify-center sm:gap-x-9">
          {SEGMENTS.map((segment) => (
            <span key={segment({}, { locale: "en" })}>
              {segment({}, { locale })}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}
