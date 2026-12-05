import { useState } from "react";
import { Button } from "@shellhub/design-system/primitives";
import { FeatureListItem, Segmented } from "@/components";
import { talkToSales } from "@/links";

const sales = talkToSales("pricing-enterprise");

const DEPLOYMENTS = [
  {
    value: "managed",
    label: "Managed by us",
    body: "A dedicated instance, operated by us. Only your namespaces are on it, and we keep it up to date.",
  },
  {
    value: "premises",
    label: "On premises",
    body: "A dedicated instance on your own infrastructure, behind your firewall, operated by your team with our support.",
  },
] as const;

const features = [
  "A dedicated instance, with no other customer on it",
  "As many namespaces as you need",
  "SAML single sign-on",
  "Instance admin panel",
  "Priority support by chat and email",
  "Rollout help from the ShellHub team",
  "Pay by credit card or wire transfer",
];

/**
 * The Enterprise plan card. A switch at the top picks between the two ways to run it, managed by
 * us or on premises, and swaps the description; the price, the list and the call to action are
 * the same for both.
 */
export function EnterpriseCard() {
  const [deployment, setDeployment] =
    useState<(typeof DEPLOYMENTS)[number]["value"]>("managed");
  const current =
    DEPLOYMENTS.find((d) => d.value === deployment) ?? DEPLOYMENTS[0];

  return (
    <div className="flex flex-col rounded-xl border border-border bg-card p-8 md:row-span-5 md:grid md:grid-rows-subgrid md:gap-y-0">
      <div className="mb-6 flex min-h-8 flex-wrap items-center justify-between gap-3">
        <h3 className="text-lg font-bold">Enterprise</h3>
        <Segmented
          label="How Enterprise runs"
          options={DEPLOYMENTS}
          value={deployment}
          onChange={setDeployment}
        />
      </div>
      <div>
        <p className="text-[2.75rem] font-bold leading-none tracking-[-0.03em]">
          Custom
        </p>
        <p className="mt-2 text-sm text-text-secondary">
          a fixed subscription, priced by fleet size.
        </p>
        <p className="mt-6 text-sm leading-relaxed text-text-secondary">
          {current.body}
        </p>
      </div>
      <p className="mt-8 border-t border-border pt-8 text-sm text-text-secondary">
        Everything in Cloud, plus
      </p>
      <ul className="mb-8 mt-3 space-y-2.5">
        {features.map((f) => (
          <FeatureListItem key={f}>{f}</FeatureListItem>
        ))}
      </ul>
      <div>
        <Button as="a" href={sales.to} variant="surface" size="lg" fullWidth>
          {sales.label}
        </Button>
      </div>
    </div>
  );
}
