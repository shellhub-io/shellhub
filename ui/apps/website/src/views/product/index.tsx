import { SiteLayout } from "@/components";
import { useLocale } from "@/components/useLocale";
import { requestDemo, startOnCloud } from "@/links";
import { m } from "@/paraglide/messages";
import { CaseBar } from "@/views/solutions/CaseBar";
import { CardSection, Closing, PageHero } from "@/views/solutions/CasePage";
import { remoteAccessIn } from "@/views/solutions/cases";
import { HeroTiles } from "@/views/solutions/HeroTiles";
import { VisualView } from "@/views/solutions/visuals";
import { FeatureDiagram } from "./diagrams";
import { FeatureBand } from "./FeatureBand";
import { featureGroupsIn, productIn } from "./features";

/**
 * The product page: what ShellHub is, then its features in four groups, each the section the
 * Product menu links to by anchor, then the closing.
 */
export default function Product() {
  const locale = useLocale();
  const product = productIn(locale);
  const featureGroups = featureGroupsIn(locale);
  const fleetVisual = remoteAccessIn(locale).hero.visual;
  return (
    <SiteLayout>
      <CaseBar
        page={m.product_crumb({}, { locale })}
        entries={featureGroups.map((g) => ({ slug: g.slug, name: g.name }))}
      />
      <PageHero
        crumb={m.product_crumb({}, { locale })}
        title={product.title}
        lead={product.lead}
      >
        <HeroTiles
          label={m.product_tiles_label({}, { locale })}
          tiles={featureGroups}
        />
        {fleetVisual && (
          <div className="mt-12">
            <VisualView visual={fleetVisual} />
          </div>
        )}
      </PageHero>

      {featureGroups.map((g, i) => (
        <div key={g.slug} id={g.slug} className="scroll-mt-28">
          {g.layout === "band" ? (
            <FeatureBand group={g} surface={i % 2 === 0} />
          ) : (
            <CardSection
              section={g.section}
              surface={i % 2 === 0}
              diagram={g.diagram && <FeatureDiagram />}
            />
          )}
        </div>
      ))}

      <Closing
        {...product.closing}
        cta={{
          primary: startOnCloud(locale),
          secondary: requestDemo("product", locale),
        }}
      />
    </SiteLayout>
  );
}
