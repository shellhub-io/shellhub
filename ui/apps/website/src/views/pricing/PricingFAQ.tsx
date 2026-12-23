import { FAQ } from "@/components/FAQ";
import { useLocale } from "@/components/useLocale";
import { m } from "@/paraglide/messages";
import { rateSummary } from "./cloudPrice";

const faqs = [
  [m.pricing_faq_device_q, m.pricing_faq_device_a],
  [m.pricing_faq_cloud_q, m.pricing_faq_cloud_a],
  [m.pricing_faq_enterprise_q, m.pricing_faq_enterprise_a],
  [m.pricing_faq_trial_q, m.pricing_faq_trial_a],
  [m.pricing_faq_support_q, m.pricing_faq_support_a],
  [m.pricing_faq_move_q, m.pricing_faq_move_a],
  [m.pricing_faq_vnc_q, m.pricing_faq_vnc_a],
  [m.pricing_faq_recording_q, m.pricing_faq_recording_a],
  [m.pricing_faq_free_q, m.pricing_faq_free_a],
] as const;

/**
 * The pricing FAQ: what counts, how each plan bills, trials, support and the edition boundary.
 */
export function PricingFAQ() {
  const locale = useLocale();
  const rates = rateSummary(locale);
  return (
    <FAQ
      items={faqs.map(([q, a]) => ({
        q: q({}, { locale }),
        a: a(rates, { locale }),
      }))}
    />
  );
}
