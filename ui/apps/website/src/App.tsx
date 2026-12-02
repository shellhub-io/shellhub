import { CurrentPathProvider } from "@/components/CurrentPath";
import { routes } from "@/routes";

/**
 * Renders the page at path, inside the context that tells the navigation which page it is on.
 * Every built page hydrates this component with its own path; a path with no route renders
 * nothing.
 */
export default function App({ path }: { path: string }) {
  const route = routes.find((r) => r.path === path);
  return (
    <CurrentPathProvider value={path}>
      {route?.element ?? null}
    </CurrentPathProvider>
  );
}
