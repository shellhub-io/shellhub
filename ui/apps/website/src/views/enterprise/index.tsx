import { SiteLayout } from "@/components";
import { PageSection, RuledGrid } from "@/components/PageBlocks";
import { talkToSales } from "@/links";
import { CTA } from "@/views/landing/CTA";
import { PageHero } from "@/views/solutions/CasePage";

/**
 * Enterprise renders the enterprise page: what the Enterprise edition adds over Cloud and the two
 * places it can run. The hero asks for sales through the shared form at /demo, or offers the plan
 * comparison; the closing offers Cloud first and the same sales form second. It only lists what
 * the edition ships today.
 */
export default function Enterprise() {
  return (
    <SiteLayout>
      <PageHero
        crumb="Enterprise"
        title="ShellHub on infrastructure you decide."
        lead="Everything in Cloud, on your own servers or on a dedicated server we run for you alone. For teams whose policy, contract or regulator says where access and data must live."
        cta={{
          primary: talkToSales("enterprise"),
          secondary: { label: "Compare plans", to: "/pricing" },
        }}
      />

      <PageSection
        eyebrow="What it adds"
        title="On top of everything in Cloud"
        surface
      >
        <div className="mt-12">
          <RuledGrid
            items={[
              {
                title: "SAML single sign-on",
                body: "People sign in to the console with your identity provider.",
              },
              {
                title: "An admin console for the instance",
                body: "Manage users, namespaces, instance API keys, settings and the license from the browser.",
              },
              {
                title: "Recordings on your server",
                body: "Sessions are recorded and kept where the instance runs, for replay and audit.",
              },
            ]}
          />
        </div>
      </PageSection>

      <PageSection eyebrow="Where it runs" title="Two ways to deploy">
        <div className="mt-12">
          <RuledGrid
            columns={2}
            items={[
              {
                label: "Self-hosted",
                title: "On your servers",
                body: "Run the instance in your own data center or cloud account. Devices and people connect to an address you control.",
              },
              {
                label: "Managed by us",
                title: "On a dedicated server",
                body: "A dedicated server we operate for you, in the region you need. Nothing is shared with other customers.",
              },
            ]}
          />
        </div>
      </PageSection>

      <CTA contact={talkToSales("enterprise")} />
    </SiteLayout>
  );
}
