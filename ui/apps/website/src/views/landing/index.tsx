import { SiteLayout } from "@/components";
import { CTA } from "./CTA";
import { FeatureGrid } from "./FeatureGrid";
import { Fleet } from "./Fleet";
import { Hero } from "./Hero";
import { HowItWorks } from "./howItWorks/HowItWorks";
import { Showcase } from "./Showcase";
import { TryIt } from "./TryIt";
import { UseCases } from "./UseCases";

/**
 * The landing page. Section order is deliberate: the pitch, then what a team does with
 * it, then how it works, then a first
 * login on the bench, then what it takes to run a fleet, then the problems it solves,
 * then what it does.
 */
export default function Landing() {
  return (
    <SiteLayout>
      <Hero />
      <Showcase />
      <HowItWorks />
      <TryIt />
      <Fleet />
      <UseCases />
      <FeatureGrid />
      <CTA />
    </SiteLayout>
  );
}
