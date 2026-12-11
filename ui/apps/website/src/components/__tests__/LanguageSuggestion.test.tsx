import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { CurrentPathProvider } from "@/components/CurrentPath";
import { LanguageSuggestion } from "@/components/LanguageSuggestion";
import { LocaleProvider } from "@/components/Locale";
import { localeStorageKey, type Locale } from "@/lib/locale";

function show(path: string, locale: Locale = "en") {
  render(
    <LocaleProvider value={locale}>
      <CurrentPathProvider value={path}>
        <LanguageSuggestion />
      </CurrentPathProvider>
    </LocaleProvider>,
  );
}

function browserSpeaks(...languages: string[]) {
  vi.spyOn(navigator, "languages", "get").mockReturnValue(languages);
}

const link = () => screen.queryByRole("link", { name: "Ver em português →" });

afterEach(() => {
  window.history.replaceState(null, "", "/");
  vi.restoreAllMocks();
  localStorage.clear();
});

describe("LanguageSuggestion", () => {
  it("keeps the query when it offers the Portuguese page", async () => {
    browserSpeaks("pt-BR");
    window.history.replaceState(null, "", "/demo?from=pricing&intent=sales");
    show("/demo");

    expect(
      await screen.findByRole("link", { name: "Ver em português →" }),
    ).toHaveAttribute("href", "/pt-br/demo?from=pricing&intent=sales");
  });

  it("offers the Portuguese page to a browser that prefers Portuguese", async () => {
    browserSpeaks("pt-BR", "en");
    show("/pricing");

    expect(
      await screen.findByRole("link", { name: "Ver em português →" }),
    ).toHaveAttribute("href", "/pt-br/pricing");
  });

  it.each<[string, string[], string | null, Locale]>([
    ["a browser that prefers English", ["en-US", "pt-BR"], null, "en"],
    ["a visitor who picked English", ["pt-BR"], "en", "en"],
    ["a page already in Portuguese", ["pt-BR"], null, "pt-BR"],
  ])("stays hidden for %s", (_, languages, stored, locale) => {
    browserSpeaks(...languages);
    if (stored) localStorage.setItem(localeStorageKey, stored);
    show("/pricing", locale);

    expect(link()).toBeNull();
  });

  it("remembers Portuguese and keeps the fragment when followed", async () => {
    const user = userEvent.setup();
    browserSpeaks("pt-BR");
    show("/product");
    window.history.replaceState(null, "", "/product#record");

    const portuguese = await screen.findByRole("link", {
      name: "Ver em português →",
    });
    portuguese.addEventListener("click", (e) => e.preventDefault());
    await user.click(portuguese);

    expect(localStorage.getItem(localeStorageKey)).toBe("pt-BR");
    expect(portuguese).toHaveAttribute("href", "/pt-br/product#record");
  });

  it("remembers English when closed, so it does not come back", async () => {
    const user = userEvent.setup();
    browserSpeaks("pt-BR");
    show("/pricing");

    await user.click(await screen.findByRole("button", { name: "Fechar" }));

    expect(link()).toBeNull();
    expect(localStorage.getItem(localeStorageKey)).toBe("en");
  });
});
