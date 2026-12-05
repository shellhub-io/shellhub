import { SiteLayout } from "@/components";
import { Hero } from "./Hero";
import { HowItWorks } from "./howItWorks/HowItWorks";
import { TryIt } from "./TryIt";
import { Fleet } from "./Fleet";
import { UseCases } from "./UseCases";
import { FeatureGrid } from "./FeatureGrid";
import { CTA } from "./CTA";

/**
 * The landing page. Section order is deliberate: the pitch, then how it works, then a first
 * login on the bench, then what it takes to run a fleet, then the problems it solves,
 * then what it does.
 */
export default function Landing() {
  return (
    <SiteLayout>
      <Hero />
      <HowItWorks />
      <TryIt />
      <Fleet />
      <UseCases />
      <FeatureGrid />
      <CTA />
    </SiteLayout>
  );
}
