import { describe, it, expect, afterEach } from "vitest";
import { render, cleanup, screen } from "@testing-library/react";
import { routes } from "@/routes";
import App from "@/App";

afterEach(cleanup);

const pageHeadings = [
  ["/", "One gateway between your team and every device in the field"],
  ["/getting-started", "Get started with ShellHub"],
  ["/enterprise", "ShellHub on infrastructure you decide."],
  ["/pricing", "Start free. Pay per device as the fleet grows."],
  ["/product", "An SSH gateway for devices you cannot reach directly."],
  ["/use-cases", "Connect to devices behind networks you do not control."],
  ["/demo", "Request a demo"],
  ["/demo/watch", "ShellHub in 10 short videos"],
];

describe("routes", () => {
  it("covers every declared route once", () => {
    const paths = routes.map((r) => r.path);
    expect(new Set(paths).size).toBe(paths.length);
    expect(pageHeadings.map(([path]) => path).sort()).toEqual(paths.sort());
  });

  it.each(pageHeadings)("%s shows its page", (path, heading) => {
    render(<App path={path} />);

    expect(
      screen.getByRole("heading", { level: 1, name: heading }),
    ).toBeInTheDocument();
  });

  it.each(routes.map((r) => [r.path, r] as const))(
    "%s has a title and a description for its head",
    (_path, route) => {
      expect(route.title).not.toBe("");
      expect(route.description.length).toBeGreaterThan(50);
      expect(route.description.length).toBeLessThanOrEqual(160);
    },
  );
});
