import { useEffect, useState } from "react";
import { cn } from "@shellhub/design-system/cn";
import { ShellHubLogo } from "@shellhub/design-system/primitives";
import { Bars3Icon, XMarkIcon } from "@heroicons/react/24/outline";
import { ActionButton } from "@/components";
import { NavAnchor } from "@/components/NavAnchor";
import { loginUrl, startOnCloud } from "@/links";
import { navEntries } from "./navData";
import { Navbar, MobileDropdown } from "./Navbar";

const loginAction = { label: "Log in", href: loginUrl, external: true };

function HeaderActions({ fullWidth = false }) {
  return (
    <>
      <ActionButton
        action={loginAction}
        variant={fullWidth ? "outline" : "ghost"}
        size="md"
        fullWidth={fullWidth}
      />
      <ActionButton
        action={startOnCloud}
        size="md"
        glow={false}
        fullWidth={fullWidth}
        iconRight={null}
      />
    </>
  );
}

/**
 * The site header, a full-width frosted bar pinned to the top edge, the same as the docs site's:
 * the desktop Navbar above lg, the mobile sheet below it. It casts its shadow only once the page
 * has scrolled under it, or while the mobile sheet is open.
 */
export function SiteHeader() {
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
        "fixed inset-x-0 top-0 z-appbar h-14 border-b border-border bg-background/40 backdrop-blur-xl transition-shadow duration-300",
        (scrolled || mobileOpen) && "shadow-lg shadow-black/10",
      )}
    >
      <div className="mx-auto flex h-full max-w-7xl items-center justify-between px-4 sm:px-8">
        <a href="/" className="shrink-0">
          <ShellHubLogo className="h-9" />
        </a>

        <button
          type="button"
          data-testid="mobile-nav-toggle"
          className="p-2 text-text-secondary lg:hidden"
          onClick={() => setMobileOpen((v) => !v)}
          aria-expanded={mobileOpen}
          aria-label={mobileOpen ? "Close menu" : "Open menu"}
        >
          {mobileOpen ? (
            <XMarkIcon className="size-5" aria-hidden="true" />
          ) : (
            <Bars3Icon className="size-5" aria-hidden="true" />
          )}
        </button>

        <Navbar />

        <div className="hidden items-center gap-2 lg:flex">
          <HeaderActions />
        </div>
      </div>

      {mobileOpen && (
        <nav
          data-testid="mobile-nav"
          className="flex flex-col gap-0.5 border-b border-border bg-background/95 px-4 py-3 shadow-xl backdrop-blur-xl sm:px-8 lg:hidden"
        >
          {navEntries.map((entry) =>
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
            <HeaderActions fullWidth />
          </div>
        </nav>
      )}
    </header>
  );
}
