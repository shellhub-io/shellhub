import { cn } from "@shellhub/design-system/cn";

interface Tile {
  slug: string;
  name: string;
  menu: string;
}

/**
 * The row of tiles under a page's hero, one per block on the page, each an anchor to its block
 * with the line the menu shows for it.
 */
export function HeroTiles({ label, tiles }: { label: string; tiles: Tile[] }) {
  return (
    <nav
      aria-label={label}
      data-markdown-skip
      className={cn(
        "mt-12 grid gap-px overflow-hidden rounded-xl border border-border bg-border sm:grid-cols-2",
        tiles.length === 5 ? "lg:grid-cols-5" : "lg:grid-cols-4",
      )}
    >
      {tiles.map((t) => (
        <a
          key={t.slug}
          href={`#${t.slug}`}
          className="bg-background px-5 py-4 transition-colors hover:bg-surface"
        >
          <span className="block text-[15px] font-semibold text-text-primary">
            {t.name}
          </span>
          <span className="mt-1 block text-[13px] text-text-secondary">
            {t.menu}
          </span>
        </a>
      ))}
    </nav>
  );
}
