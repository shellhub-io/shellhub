import { useEffect, useState } from "react";
import IconFilmReel from "~icons/ph/film-reel-duotone";
import IconHardDrives from "~icons/ph/hard-drives-duotone";
import IconPlugsConnected from "~icons/ph/plugs-connected-duotone";
import IconShieldCheck from "~icons/ph/shield-check-duotone";
import { SiteLayout } from "@/components";
import { PageGlow } from "@/components/Glow";
import { PageTitle } from "@/components/PageTitle";
import { IconTile } from "@/components/IconTile";
import { demoOrigin } from "@/links";
import { useLocationSearch } from "@/lib/hydration";
import type { Intent } from "@/lib/salesLead";
import { DemoForm } from "./DemoForm";
import { ExitOffer } from "./ExitOffer";

const COPY: Record<Intent, { title: string; lead: string }> = {
  demo: {
    title: "Request a demo",
    lead: "Tell us about your devices and your team, and we will walk you through ShellHub on a case like yours.",
  },
  sales: {
    title: "Talk to sales",
    lead: "Plans for a larger fleet, a dedicated server run by us or ShellHub on your own infrastructure, and how the contract works.",
  },
};

const TOPICS = [
  {
    icon: IconPlugsConnected,
    title: "Reaching your devices",
    body: "The agent dials out, so devices behind NAT, 4G or a customer's firewall are reached without a public IP.",
  },
  {
    icon: IconShieldCheck,
    title: "Who gets in",
    body: "Access by identity and policy, with a new key let in only after its owner adds it to their identities.",
  },
  {
    icon: IconFilmReel,
    title: "What stays on record",
    body: "Sessions recorded on the server, so you can replay who did what on which device.",
  },
  {
    icon: IconHardDrives,
    title: "Where it runs and what it costs",
    body: "ShellHub Cloud, a dedicated server we run or your own infrastructure, priced for your fleet.",
  },
];

/**
 * Demo renders the page that reaches the team, at /demo: what a call goes through, next to the
 * form. ?intent=sales titles it for sales, the browser tab included; any other intent, or none,
 * asks for a demo. ?from names the page that linked here, cut to 64 characters, and an empty or
 * missing from goes out as "direct". Both go out with the request. A visitor who would rather watch
 * than talk finds the recorded demo through a link in the form, or through the offer the page makes
 * as the pointer leaves it.
 */
export default function Demo() {
  const search = useLocationSearch();
  const { page, intent } = demoOrigin(search);
  const copy = COPY[intent];
  useEffect(() => {
    document.title = `${copy.title} | ShellHub`;
  }, [copy.title]);
  const [sent, setSent] = useState(false);

  return (
    <SiteLayout>
      <section className="relative overflow-clip pt-28 sm:pt-32">
        <PageGlow />
        <div className="relative mx-auto grid max-w-7xl gap-12 px-4 pb-24 sm:px-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] lg:gap-16">
          <div className="lg:sticky lg:top-28 lg:self-start lg:pt-2">
            <PageTitle>{copy.title}</PageTitle>
            <p className="mt-5 max-w-md text-pretty text-[18px] leading-relaxed text-text-secondary">
              {copy.lead}
            </p>
            <h2 className="mt-12 text-sm font-semibold text-text-primary">
              What we will go through
            </h2>
            <ul className="mt-5 space-y-6">
              {TOPICS.map((t) => (
                <li key={t.title} className="flex gap-4">
                  <IconTile icon={t.icon} />
                  <div>
                    <h3 className="text-[15px] font-semibold">{t.title}</h3>
                    <p className="mt-1 text-sm leading-relaxed text-text-secondary">
                      {t.body}
                    </p>
                  </div>
                </li>
              ))}
            </ul>
          </div>
          <DemoForm origin={{ page, intent }} onSent={() => setSent(true)} />
        </div>
      </section>
      <ExitOffer disabled={sent} />
    </SiteLayout>
  );
}
