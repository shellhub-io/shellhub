import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";

afterEach(cleanup);

global.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};
