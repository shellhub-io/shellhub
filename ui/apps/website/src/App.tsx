import { CurrentPathProvider } from "@/components/CurrentPath";
import { LocaleProvider } from "@/components/Locale";
import { baseLocale, type Locale } from "@/lib/locale";
import { routes } from "@/routes";

/**
 * Renders the page at path in locale, inside the contexts that tell the navigation which page it
 * is on and which language it is in. path is the English path, with no language prefix. Every
 * built page hydrates this component with its own path and locale; a path with no route renders
 * nothing.
 */
export default function App({
  path,
  locale = baseLocale,
}: {
  path: string;
  locale?: Locale;
}) {
  const route = routes.find((r) => r.path === path);
  return (
    <LocaleProvider value={locale}>
      <CurrentPathProvider value={path}>
        {route?.element ?? null}
      </CurrentPathProvider>
    </LocaleProvider>
  );
}
