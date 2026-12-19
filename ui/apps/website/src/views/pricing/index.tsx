import { SiteLayout } from "@/components";
import { ComparisonTable } from "./ComparisonTable";
import { HeroPricing } from "./HeroPricing";
import { PricingFAQ } from "./PricingFAQ";
import { TierCards } from "./TierCards";

/**
 * The pricing page: the plans, then the full comparison, then the questions the plans raise.
 */
export default function Pricing() {
  return (
    <SiteLayout>
      <HeroPricing />
      <TierCards />
      <ComparisonTable />
      <PricingFAQ />
    </SiteLayout>
  );
}
