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
  ["/about", "Built by embedded Linux engineers."],
  ["/help", "How can we help?"],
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

  it("gives every route a title and a 51 to 160 character description", () => {
    const unfit = routes.filter(
      (r) =>
        r.title === "" ||
        r.description.length <= 50 ||
        r.description.length > 160,
    );
    expect(unfit.map((r) => r.path)).toEqual([]);
  });
});
