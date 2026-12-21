const PLAYWRIGHT_TEST_MODULE = /^@?playwright.test$/;
const DATA_STORE_SERVICES = new Set(["postgres", "redis"]);

export default {
  meta: { name: "e2e" },
  rules: {
    "no-dynamic-playwright-test-import": {
      meta: {
        type: "problem",
        messages: {
          useFixture:
            "Import test from ./test: its fixture records each executed test for ui/scripts/e2e.sh.",
        },
      },
      create(context) {
        return {
          ImportExpression(node) {
            const { source } = node;
            if (
              source.type === "Literal" &&
              typeof source.value === "string" &&
              PLAYWRIGHT_TEST_MODULE.test(source.value)
            ) {
              context.report({ node, messageId: "useFixture" });
            }
          },
        };
      },
    },
    "no-data-store-exec": {
      meta: {
        type: "problem",
        messages: {
          useOperatorPath:
            "Reach the {{service}} service through the API, the admin CLI or a named helper in seed.ts, so no spec knows a table or a cache key.",
        },
      },
      create(context) {
        return {
          CallExpression(node) {
            const [service] = node.arguments;
            if (
              node.callee.type === "Identifier" &&
              node.callee.name === "composeExec" &&
              service?.type === "Literal" &&
              DATA_STORE_SERVICES.has(service.value)
            ) {
              context.report({
                node,
                messageId: "useOperatorPath",
                data: { service: service.value },
              });
            }
          },
        };
      },
    },
  },
};
