import { startOnCloud, talkToSales } from "@/links";
import { PageHero } from "@/views/solutions/CasePage";

const cta = {
  primary: startOnCloud(),
  secondary: talkToSales("pricing"),
};

/**
 * HeroPricing opens the pricing page the way PageHero opens /product, /use-cases and /enterprise:
 * the page name, the title on the left, the lead and the two calls to action on the right.
 */
export function HeroPricing() {
  return (
    <PageHero
      crumb="Pricing"
      title="Start free. Pay per device as the fleet grows."
      lead="Cloud is free for three devices, then priced per device. Enterprise is a server of your own, run by us or by you."
      cta={cta}
    />
  );
}
