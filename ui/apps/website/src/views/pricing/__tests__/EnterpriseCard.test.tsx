import { renderPage } from "@shellhub/agents/markdown";
import { nodesOf, parse } from "@shellhub/agents/mdast";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { m } from "@/paraglide/messages";
import { EnterpriseCard } from "../EnterpriseCard";

describe("EnterpriseCard", () => {
  it("names both deployments in the page's Markdown copy", () => {
    const html = renderToStaticMarkup(
      <main>
        <EnterpriseCard />
      </main>,
    );

    const page = renderPage(html, "https://shellhub.io/pricing", {
      content: "main",
    });

    expect(page).toBeDefined();
    const texts = nodesOf(parse(page?.markdown ?? ""), "text");
    for (const body of [
      m.pricing_enterprise_managed_body(),
      m.pricing_enterprise_premises_body(),
    ])
      expect(texts).toContainEqual(expect.objectContaining({ value: body }));
  });
});
