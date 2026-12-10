import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { test as base } from "@playwright/test";

export const test = base.extend<{ recordExecuted: void }>({
  recordExecuted: [
    // eslint-disable-next-line no-empty-pattern -- Playwright reads a fixture's dependencies from this destructuring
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
