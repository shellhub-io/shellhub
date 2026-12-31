import { cn } from "@shellhub/design-system/cn";
import { Button } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { FeatureListItem, Segmented } from "@/components";
import { useLocale } from "@/components/useLocale";
import { localeHref } from "@/lib/locale";
import { talkToSales } from "@/links";
import { m } from "@/paraglide/messages";

const DEPLOYMENTS = [
  {
    value: "managed",
    label: m.pricing_enterprise_managed,
    body: m.pricing_enterprise_managed_body,
  },
  {
    value: "premises",
    label: m.pricing_enterprise_premises,
    body: m.pricing_enterprise_premises_body,
  },
] as const;

const features = [
  m.pricing_enterprise_f1,
  m.pricing_enterprise_f2,
  m.pricing_enterprise_f3,
  m.pricing_enterprise_f4,
  m.pricing_enterprise_f5,
  m.pricing_enterprise_f6,
];

/**
 * The Enterprise plan card. A switch at the top picks between the two ways to run it, managed by
 * us or on premises, and swaps the description. The page always holds both descriptions, so its
 * Markdown copy names both ways. The price, the list and the call to action are the same for both.
 */
export function EnterpriseCard() {
  const locale = useLocale();
  const sales = talkToSales("pricing-enterprise", locale);
  const [deployment, setDeployment] =
    useState<(typeof DEPLOYMENTS)[number]["value"]>("managed");

  return (
    <div className="flex flex-col rounded-xl border border-border bg-card p-8 md:row-span-5 md:grid md:grid-rows-subgrid md:gap-y-0">
      <div className="mb-6 flex min-h-8 flex-wrap items-center justify-between gap-3">
        <h3 className="text-lg font-bold">Enterprise</h3>
        <Segmented
          label={m.pricing_enterprise_switch({}, { locale })}
          options={DEPLOYMENTS.map((d) => ({
            value: d.value,
            label: d.label({}, { locale }),
          }))}
          value={deployment}
          onChange={setDeployment}
        />
      </div>
      <div>
        <p className="text-[2.75rem] font-semibold leading-none tracking-[-0.01em]">
          {m.pricing_enterprise_price({}, { locale })}
        </p>
        <p className="mt-2 text-sm text-text-secondary">
          {m.pricing_enterprise_price_note({}, { locale })}
        </p>
        <div className="mt-6 grid text-sm leading-relaxed text-text-secondary">
          {DEPLOYMENTS.map((d) => (
            <p
              key={d.value}
              className={cn(
                "col-start-1 row-start-1",
                d.value !== deployment && "invisible",
              )}
            >
              {d.body({}, { locale })}
            </p>
          ))}
        </div>
      </div>
      <p className="mt-8 border-t border-border pt-8 text-sm text-text-secondary">
        {m.pricing_enterprise_plus({}, { locale })}
      </p>
      <ul className="mb-8 mt-3 space-y-2.5">
        {features.map((f) => (
          <FeatureListItem key={f({}, { locale: "en" })}>
            {f({}, { locale })}
          </FeatureListItem>
        ))}
      </ul>
      <div>
        <Button
          as="a"
          href={localeHref(sales.to, locale)}
          variant="surface"
          size="lg"
          fullWidth
        >
          {sales.label}
        </Button>
      </div>
    </div>
  );
}
