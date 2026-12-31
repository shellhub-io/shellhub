import { Bars3Icon, XMarkIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { ShellHubLogo } from "@shellhub/design-system/primitives";
import { useEffect, useState } from "react";
import { ActionButton } from "@/components";
import { LanguageSwitch } from "@/components/LanguageSwitch";
import { NavAnchor } from "@/components/NavAnchor";
import { useLocale } from "@/components/useLocale";
import { localeHref } from "@/lib/locale";
import { loginUrl, startOnCloud } from "@/links";
import { m } from "@/paraglide/messages";
import { Navbar, MobileDropdown } from "./Navbar";
import { navEntries } from "./navData";

function HeaderActions({ fullWidth = false }) {
  const locale = useLocale();
  const loginAction = {
    label: m.nav_log_in({}, { locale }),
    href: loginUrl,
    external: true,
  };
  return (
    <>
      <ActionButton
        action={loginAction}
        variant={fullWidth ? "outline" : "ghost"}
        size="md"
        fullWidth={fullWidth}
      />
      <ActionButton
        action={startOnCloud(locale)}
        size="md"
        glow={false}
        fullWidth={fullWidth}
        iconRight={null}
      />
    </>
  );
}

/**
 * The site header, a full-width bar pinned to the top edge:
 * the desktop Navbar above lg, the mobile sheet below it. It is clear over the top
 * of the page, and turns frosted with a shadow once the page has scrolled under it or while the
 * mobile sheet is open.
 */
export function SiteHeader() {
  const locale = useLocale();
  const [mobileOpen, setMobileOpen] = useState(false);
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 0);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  useEffect(() => {
    document.documentElement.toggleAttribute("data-menu-open", mobileOpen);
    return () => document.documentElement.removeAttribute("data-menu-open");
  }, [mobileOpen]);

  const closeMobile = () => setMobileOpen(false);

  return (
    <header
      className={cn(
        "fixed inset-x-0 top-0 z-appbar h-14 transition-[background-color,box-shadow] duration-300",
        (scrolled || mobileOpen) &&
          "bg-background/80 shadow-lg shadow-text-primary/5 backdrop-blur-xl",
      )}
    >
      <div className="mx-auto flex h-full max-w-7xl items-center justify-between px-4 sm:px-8">
        <a href={localeHref("/", locale)} className="shrink-0">
          <ShellHubLogo fill="currentColor" className="h-9 text-primary" />
        </a>

        <button
          type="button"
          className="p-2 text-text-secondary lg:hidden"
          onClick={() => setMobileOpen((v) => !v)}
          aria-expanded={mobileOpen}
          aria-label={
            mobileOpen
              ? m.nav_close_menu({}, { locale })
              : m.nav_open_menu({}, { locale })
          }
        >
          {mobileOpen ? (
            <XMarkIcon className="size-5" aria-hidden="true" />
          ) : (
            <Bars3Icon className="size-5" aria-hidden="true" />
          )}
        </button>

        <Navbar />

        <div className="hidden items-center gap-2 lg:flex">
          <LanguageSwitch />
          <HeaderActions />
        </div>
      </div>

      {mobileOpen && (
        <nav
          aria-label={m.nav_menu({}, { locale })}
          className="flex flex-col gap-0.5 border-b border-border bg-background/95 px-4 py-3 shadow-xl backdrop-blur-xl sm:px-8 lg:hidden"
        >
          {navEntries(locale).map((entry) =>
            entry.kind === "link" ? (
              <NavAnchor
                key={entry.label}
                href={entry.href}
                onClick={closeMobile}
                className="rounded-lg px-3 py-2 text-[13px] font-medium text-text-secondary"
              >
                {entry.label}
              </NavAnchor>
            ) : (
              <MobileDropdown
                key={entry.label}
                label={entry.label}
                items={entry.items}
                overview={entry.overview}
                onNavigate={closeMobile}
              />
            ),
          )}
          <div className="mt-1 flex flex-col gap-2 border-t border-border pt-2">
            <LanguageSwitch className="px-1" />
            <HeaderActions fullWidth />
          </div>
        </nav>
      )}
    </header>
  );
}
