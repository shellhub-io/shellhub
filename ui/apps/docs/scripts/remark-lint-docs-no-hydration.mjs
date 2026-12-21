import {
  hydrationMessage,
  isHydrationDirective,
  jsxHydrationAttributes,
} from "./hydration.mjs";

const jsxElements = new Set(["mdxJsxFlowElement", "mdxJsxTextElement"]);

function report(file, name, place) {
  const message = file.message(`${hydrationMessage}: ${name}`, place);
  message.source = "remark-lint";
  message.ruleId = "docs-no-hydration";
}

function reportInEstree(file, estree) {
  for (const { name, node } of jsxHydrationAttributes(estree)) {
    report(file, name, {
      line: node.loc.start.line,
      column: node.loc.start.column + 1,
    });
  }
}

function reportHydration(node, file) {
  if (node.data?.estree) reportInEstree(file, node.data.estree);
  if (jsxElements.has(node.type)) {
    for (const attribute of node.attributes) {
      if (attribute.type !== "mdxJsxAttribute") {
        if (attribute.data?.estree) reportInEstree(file, attribute.data.estree);
      } else if (isHydrationDirective(attribute.name)) {
        report(file, attribute.name, attribute.position ?? node.position);
      } else if (attribute.value?.data?.estree) {
        reportInEstree(file, attribute.value.data.estree);
      }
    }
  }
  for (const child of node.children ?? []) reportHydration(child, file);
}

export default function remarkLintDocsNoHydration() {
  return (tree, file) => reportHydration(tree, file);
}
