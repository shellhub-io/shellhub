import { useLocale } from "@/components/useLocale";
import { startOnCloud, talkToSales } from "@/links";
import { m } from "@/paraglide/messages";
import { PageHero } from "@/views/solutions/CasePage";

/**
 * HeroPricing opens the pricing page the way PageHero opens /product, /use-cases and /enterprise:
 * the page name, the title on the left, the lead and the two calls to action on the right.
 */
export function HeroPricing() {
  const locale = useLocale();
  return (
    <PageHero
      crumb={m.pricing_crumb({}, { locale })}
      title={m.pricing_title({}, { locale })}
      lead={m.pricing_lead({}, { locale })}
      cta={{
        primary: startOnCloud(locale),
        secondary: talkToSales("pricing", locale),
      }}
    />
  );
}
