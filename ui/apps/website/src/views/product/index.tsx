import { SiteLayout } from "@/components";
import { CaseBar } from "@/views/solutions/CaseBar";
import { HeroTiles } from "@/views/solutions/HeroTiles";
import {
  CardSection,
  Closing,
  PageHero,
  PlatformStrip,
} from "@/views/solutions/CasePage";
import { remoteAccess } from "@/views/solutions/cases";
import { VisualView } from "@/views/solutions/visuals";
import { FeatureDiagram } from "./diagrams";
import { FeatureBand } from "./FeatureBand";
import { featureGroups, product } from "./features";
import { requestDemo, startOnCloud } from "@/links";

/**
 * The product page: what ShellHub is, then its features in four groups, each the section the
 * Product menu links to by anchor, then the platform strip and the closing.
 */
export default function Product() {
  const fleetVisual = remoteAccess.hero.visual;
  return (
    <SiteLayout>
      <CaseBar
        page="Product"
        entries={featureGroups.map((g) => ({ slug: g.slug, name: g.name }))}
      />
      <PageHero crumb="Product" title={product.title} lead={product.lead}>
        <HeroTiles label="Features on this page" tiles={featureGroups} />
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

      <PlatformStrip />
      <Closing
        {...product.closing}
        cta={{ primary: startOnCloud, secondary: requestDemo("product") }}
      />
    </SiteLayout>
  );
}
