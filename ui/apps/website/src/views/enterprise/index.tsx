import { SiteLayout } from "@/components";
import { PageSection, RuledGrid } from "@/components/PageBlocks";
import { useLocale } from "@/components/useLocale";
import { talkToSales } from "@/links";
import { m } from "@/paraglide/messages";
import { CTA } from "@/views/landing/CTA";
import { PageHero } from "@/views/solutions/CasePage";

/**
 * Enterprise renders the enterprise page: what the Enterprise edition adds over Cloud and the two
 * places it can run. The hero asks for sales through the shared form at /demo, or offers the plan
 * comparison; the closing offers Cloud first and the same sales form second. It only lists what
 * the edition ships today.
 */
export default function Enterprise() {
  const locale = useLocale();
  const t = (
    message: (inputs: object, options: { locale: typeof locale }) => string,
  ) => message({}, { locale });
  return (
    <SiteLayout>
      <PageHero
        crumb={t(m.enterprise_crumb)}
        title={t(m.enterprise_title)}
        lead={t(m.enterprise_lead)}
        cta={{
          primary: talkToSales("enterprise", locale),
          secondary: { label: t(m.enterprise_compare), to: "/pricing" },
        }}
      />

      <PageSection
        eyebrow={t(m.enterprise_adds_eyebrow)}
        title={t(m.enterprise_adds_title)}
        surface
      >
        <div className="mt-12">
          <RuledGrid
            items={[
              {
                title: t(m.enterprise_sso_title),
                body: t(m.enterprise_sso_body),
              },
              {
                title: t(m.enterprise_admin_title),
                body: t(m.enterprise_admin_body),
              },
              {
                title: t(m.enterprise_recordings_title),
                body: t(m.enterprise_recordings_body),
              },
            ]}
          />
        </div>
      </PageSection>

      <PageSection
        eyebrow={t(m.enterprise_where_eyebrow)}
        title={t(m.enterprise_where_title)}
      >
        <div className="mt-12">
          <RuledGrid
            columns={2}
            items={[
              {
                label: t(m.enterprise_self_label),
                title: t(m.enterprise_self_title),
                body: t(m.enterprise_self_body),
              },
              {
                label: t(m.enterprise_managed_label),
                title: t(m.enterprise_managed_title),
                body: t(m.enterprise_managed_body),
              },
            ]}
          />
        </div>
      </PageSection>

      <CTA contact={talkToSales("enterprise", locale)} />
    </SiteLayout>
  );
}
