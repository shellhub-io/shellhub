import { describe, it, expect, afterEach } from "vitest";
import { render, cleanup, screen } from "@testing-library/react";
import { routes } from "@/routes";
import App from "@/App";
import { hasPage, locales, translatedPaths } from "@/lib/locale";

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

  it.each(translatedPaths["pt-BR"].filter((p) => !p.startsWith("/legal")))(
    "renders %s in Portuguese",
    (path) => {
      const { unmount } = render(<App path={path} locale="en" />);
      const english = screen.getByRole("heading", { level: 1 }).textContent;
      unmount();

      render(<App path={path} locale="pt-BR" />);

      expect(screen.getByRole("heading", { level: 1 }).textContent).not.toBe(
        english,
      );
    },
  );

  it("shows the help page in Portuguese", () => {
    render(<App path="/help" locale="pt-BR" />);

    expect(
      screen.getByRole("heading", { level: 1, name: "Como podemos ajudar?" }),
    ).toBeInTheDocument();
  });

  it.each(locales)(
    "gives every %s page a title and a 51 to 160 character description",
    (locale) => {
      const unfit = routes
        .filter((r) => hasPage(r.path, locale))
        .filter((r) => {
          const description = r.description(locale);
          return (
            r.title(locale) === "" ||
            description.length <= 50 ||
            description.length > 160
          );
        });
      expect(unfit.map((r) => r.path)).toEqual([]);
    },
  );
});
