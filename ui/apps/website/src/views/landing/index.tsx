import { SiteLayout } from "@/components";
import { CTA } from "./CTA";
import { FeatureGrid } from "./FeatureGrid";
import { Fleet } from "./Fleet";
import { Hero } from "./Hero";
import { HowItWorks } from "./howItWorks/HowItWorks";
import { TryIt } from "./TryIt";
import { UseCases } from "./UseCases";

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
