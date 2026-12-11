import { afterEach, describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CurrentPathProvider } from "@/components/CurrentPath";
import { LanguageSwitch } from "@/components/LanguageSwitch";
import { LocaleProvider } from "@/components/Locale";
import { trackLinkClicks } from "@/lib/analytics";
import { localeStorageKey, type Locale } from "@/lib/locale";
import { consentStorageKey } from "@/links";

function show(path: string, locale: Locale) {
  render(
    <LocaleProvider value={locale}>
      <CurrentPathProvider value={path}>
        <LanguageSwitch />
      </CurrentPathProvider>
    </LocaleProvider>,
  );
}

afterEach(() => {
  window.history.replaceState(null, "", "/");
  localStorage.clear();
  delete window.dataLayer;
});

describe("LanguageSwitch", () => {
  it.each<[Locale, string, string]>([
    ["en", "Português", "/pt-br/pricing"],
    ["pt-BR", "English", "/pricing"],
  ])("on a %s page links the twin named %s", (locale, name, href) => {
    show("/pricing", locale);

    expect(screen.getByRole("link", { name })).toHaveAttribute("href", href);
  });

  it("remembers the language and keeps the fragment when followed", async () => {
    const user = userEvent.setup();
    show("/product", "en");
    window.history.replaceState(null, "", "/product#record");

    const link = screen.getByRole("link", { name: "Português" });
    link.addEventListener("click", (e) => e.preventDefault());
    await user.click(link);

    expect(localStorage.getItem(localeStorageKey)).toBe("pt-BR");
    expect(link).toHaveAttribute("href", "/pt-br/product#record");
  });

  it("reports no call to action when it switches the language of /demo", async () => {
    const user = userEvent.setup();
    localStorage.setItem(consentStorageKey, "granted");
    window.dataLayer = [];
    const stop = trackLinkClicks();
    show("/demo", "en");
    window.history.replaceState(null, "", "/demo?from=pricing&intent=sales");

    const link = screen.getByRole("link", { name: "Português" });
    link.addEventListener("click", (e) => e.preventDefault());
    await user.click(link);
    stop();

    expect(window.dataLayer).toEqual([]);
  });

  it("renders nothing on the 404 page", () => {
    show("/404", "pt-BR");

    expect(screen.queryByRole("link")).toBeNull();
  });
});
