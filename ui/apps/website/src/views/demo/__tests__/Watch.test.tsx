import { afterEach, describe, expect, it } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { LocaleProvider } from "@/components/Locale";
import { consentStorageKey } from "@/links";
import Watch from "../watch";

function playing(region = "Now playing") {
  const player = screen.getByRole("region", { name: region });
  return new URL(within(player).getByTitle(/./).getAttribute("src") ?? "");
}

afterEach(() => {
  window.history.replaceState(null, "", "/");
  window.localStorage.clear();
  delete window.dataLayer;
});

describe("Watch", () => {
  it("opens on the first chapter without playing it", () => {
    render(<Watch />);

    expect(playing().pathname).toBe("/embed/ZdbRqotPZSU");
    expect(playing().searchParams.has("autoplay")).toBe(false);
    expect(
      screen.getByRole("button", { name: /How the gateway works/ }),
    ).toHaveAttribute("aria-current", "true");
  });

  it("plays the chapter picked from the Portuguese list", async () => {
    const user = userEvent.setup();
    render(
      <LocaleProvider value="pt-BR">
        <Watch />
      </LocaleProvider>,
    );

    await user.click(
      screen.getByRole("button", { name: /Políticas de acesso/ }),
    );

    expect(
      screen.getByRole("button", { name: /Políticas de acesso/ }),
    ).toHaveAttribute("aria-current", "true");
    expect(playing("Tocando agora").pathname).toBe("/embed/IgyitvsPYp0");
  });

  it("plays the chapter picked from the list", async () => {
    const user = userEvent.setup();
    render(<Watch />);

    await user.click(screen.getByRole("button", { name: /Access policies/ }));

    expect(playing().pathname).toBe("/embed/IgyitvsPYp0");
    expect(playing().searchParams.get("autoplay")).toBe("1");
    expect(
      screen.getByRole("heading", { level: 2, name: "Access policies" }),
    ).toBeInTheDocument();
  });

  it("plays and reports the first chapter when it is picked on a fresh page", async () => {
    window.localStorage.setItem(consentStorageKey, "granted");
    window.dataLayer = [];
    const user = userEvent.setup();
    render(<Watch />);

    await user.click(
      screen.getByRole("button", { name: /How the gateway works/ }),
    );

    expect(playing().searchParams.get("autoplay")).toBe("1");
    expect(window.dataLayer).toEqual([
      {
        event: "demo_chapter_play",
        chapter: "How the gateway works",
        index: 0,
      },
    ]);
  });

  it("reports a chapter once when it is picked again while playing", async () => {
    window.localStorage.setItem(consentStorageKey, "granted");
    window.dataLayer = [];
    const user = userEvent.setup();
    render(<Watch />);

    await user.click(screen.getByRole("button", { name: /Access policies/ }));
    await user.click(screen.getByRole("button", { name: /Access policies/ }));

    expect(window.dataLayer).toHaveLength(1);
  });

  it("reports the chapter picked to a visitor who accepted cookies", async () => {
    window.localStorage.setItem(consentStorageKey, "granted");
    window.dataLayer = [];
    const user = userEvent.setup();
    render(<Watch />);

    await user.click(screen.getByRole("button", { name: /Access policies/ }));

    expect(window.dataLayer).toEqual([
      {
        event: "demo_chapter_play",
        chapter: "Access policies",
        index: 6,
      },
    ]);
  });

  it("moves to the next chapter, and ends on Cloud after the last", async () => {
    const user = userEvent.setup();
    render(<Watch />);

    await user.click(
      screen.getByRole("button", { name: "Next: Connect your first device" }),
    );
    expect(playing().pathname).toBe("/embed/qj7sHjrQBdc");

    await user.click(
      screen.getByRole("button", { name: /Organize hundreds of devices/ }),
    );
    expect(screen.queryByRole("button", { name: /^Next:/ })).toBeNull();
    expect(
      within(screen.getByRole("region", { name: "Now playing" })).getByRole(
        "link",
        { name: "Start free on Cloud" },
      ),
    ).toBeInTheDocument();
  });

  it.each([
    ["/demo/watch?from=demo-exit", "/demo?from=demo-exit&intent=sales"],
    ["/demo/watch", "/demo?from=demo-watch&intent=sales"],
  ])("offers sales on %s", (url, href) => {
    window.history.replaceState(null, "", url);
    render(<Watch />);

    expect(screen.getByRole("link", { name: "Talk to sales" })).toHaveAttribute(
      "href",
      href,
    );
  });

  it("leaves sales out for the reader of the email link", () => {
    window.history.replaceState(null, "", "/demo/watch?from=email");
    render(<Watch />);

    expect(screen.queryByRole("link", { name: "Talk to sales" })).toBeNull();
  });
});
