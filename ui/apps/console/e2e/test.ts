import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { test as base } from "@playwright/test";

/**
 * The Playwright test every spec imports. When E2E_EXECUTED_DIR is set, its automatic fixture
 * records there each executed test, with whether it ended as expected, which ui/scripts/e2e.sh
 * reads to tell a test that ran from one that was skipped. Without it the fixture records nothing.
 */
export const test = base.extend<{ recordExecuted: void }>({
  recordExecuted: [
    async ({}, use, testInfo) => {
      await use();

      const dir = process.env.E2E_EXECUTED_DIR;
      if (!dir || testInfo.status === "skipped") return;

      const asExpected = testInfo.status === testInfo.expectedStatus;

      writeFileSync(
        join(dir, `${testInfo.testId}.${testInfo.retry}`),
        asExpected ? "passed\n" : "failed\n",
        { flag: "wx" },
      );
    },
    { auto: true },
  ],
});
