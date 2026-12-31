import { ChevronDownIcon, ChevronRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { useEffect, useState } from "react";

interface Entry {
  slug: string;
  name: string;
}

/**
 * CaseBar follows the reader down a long page once the element with id="top" (PageHero's) scrolls
 * out of view: the page's name, which leads back to #top, then every entry as an anchor to the
 * element whose id is its slug, with the one in view marked. On a phone the row becomes the name
 * of the entry in view, which opens the list on a tap. On a page with no id="top" element, or
 * with none of the slugs as ids, the bar never appears.
 */
export function CaseBar({ page, entries }: { page: string; entries: Entry[] }) {
  const [shown, setShown] = useState(false);
  const [current, setCurrent] = useState<string | undefined>();
  const [open, setOpen] = useState(false);

  useEffect(() => {
    const hero = document.getElementById("top");
    const sections = entries
      .map((e) => document.getElementById(e.slug))
      .filter((el): el is HTMLElement => el !== null);
    if (!hero || sections.length === 0) return;

    const heroWatch = new IntersectionObserver(
      ([e]) => setShown(!e.isIntersecting),
      { rootMargin: "-56px 0px 0px 0px" },
    );
    heroWatch.observe(hero);

    const sectionWatch = new IntersectionObserver(
      (hits) => {
        const visible = hits.filter((h) => h.isIntersecting);
        if (visible.length > 0) setCurrent(visible[0].target.id);
      },
      { rootMargin: "-40% 0px -55% 0px" },
    );
    sections.forEach((s) => sectionWatch.observe(s));

    return () => {
      heroWatch.disconnect();
      sectionWatch.disconnect();
    };
  }, [entries]);

  const label = entries.find((e) => e.slug === current)?.name ?? page;

  const top = (onPick: () => void) => (
    <a
      href="#top"
      onClick={onPick}
      className="shrink-0 font-medium text-text-secondary hover:text-text-primary"
    >
      {page}
    </a>
  );

  const link = (e: Entry, onPick: () => void) => (
    <a
      key={e.slug}
      href={`#${e.slug}`}
      onClick={onPick}
      aria-current={current === e.slug ? "location" : undefined}
      className={cn(
        "whitespace-nowrap transition-colors hover:text-text-primary",
        current === e.slug
          ? "font-medium text-text-primary"
          : "text-text-secondary",
      )}
    >
      {e.name}
    </a>
  );

  return (
    <div
      data-markdown-skip
      inert={!shown}
      className={cn(
        "fixed inset-x-0 top-14 z-raised border-b border-border bg-background/60 shadow-lg shadow-text-primary/5 backdrop-blur-xl transition-[opacity,transform] duration-200 [[data-menu-open]_&]:hidden",
        shown ? "opacity-100" : "pointer-events-none -translate-y-2 opacity-0",
      )}
    >
      <div className="mx-auto hidden max-w-7xl items-center gap-6 px-8 py-2.5 text-[13px] lg:flex">
        {top(() => undefined)}
        <ChevronRightIcon
          aria-hidden="true"
          className="-mx-3 size-3.5 shrink-0 text-text-muted"
        />
        <nav aria-label={page} className="flex items-center gap-5">
          {entries.map((e) => link(e, () => undefined))}
        </nav>
      </div>
      <div className="lg:hidden">
        <button
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="flex w-full items-center justify-between px-4 py-2.5 text-left text-[13px]"
        >
          <span className="font-medium text-text-primary">{label}</span>
          <ChevronDownIcon
            aria-hidden="true"
            className={cn(
              "size-4 text-text-muted transition-transform",
              open && "rotate-180",
            )}
          />
        </button>
        {open && (
          <nav
            aria-label={page}
            className="flex flex-col gap-3 border-t border-border bg-background px-4 py-3 text-[14px]"
          >
            {top(() => setOpen(false))}
            <div className="ml-1.5 flex flex-col gap-3 border-l border-border pl-4">
              {entries.map((e) => link(e, () => setOpen(false)))}
            </div>
          </nav>
        )}
      </div>
    </div>
  );
}
