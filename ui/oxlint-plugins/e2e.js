const PLAYWRIGHT_TEST_MODULE = /^@?playwright.test$/;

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
  },
};
