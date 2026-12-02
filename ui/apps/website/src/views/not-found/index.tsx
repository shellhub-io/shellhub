import { SiteLayout } from "@/components";
import { CurrentPathProvider } from "@/components/CurrentPath";
import { PageGlow } from "@/components/Glow";
import { PageTitle } from "@/components/PageTitle";
import { docsUrl } from "@/links";

const WAYS = [
  { label: "Home", href: "/" },
  { label: "Product", href: "/product" },
  { label: "Use cases", href: "/use-cases" },
  { label: "Documentation", href: docsUrl },
];

/**
 * NotFound renders the page Cloudflare Pages serves, with a 404, for a path the site does not have:
 * what happened and where to go instead.
 */
export default function NotFound() {
  return (
    <CurrentPathProvider value="/404">
      <SiteLayout>
        <section className="relative overflow-clip px-4 pb-32 pt-40 text-center sm:px-8">
          <PageGlow />
          <div className="relative">
            <p className="font-mono text-sm text-primary">404</p>
            <PageTitle className="mt-4">Page not found</PageTitle>
            <p className="mx-auto mt-5 max-w-md text-pretty text-[17px] leading-relaxed text-text-secondary">
              Nothing lives at this address. The link may be old or mistyped.
            </p>
            <ul className="mt-10 flex flex-wrap justify-center gap-x-8 gap-y-3 text-[15px] font-medium">
              {WAYS.map((w) => (
                <li key={w.label}>
                  <a href={w.href} className="text-primary hover:underline">
                    {w.label}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        </section>
      </SiteLayout>
    </CurrentPathProvider>
  );
}
