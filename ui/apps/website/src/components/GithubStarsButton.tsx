import { useEffect, useState } from "react";
import { Button, GithubIcon } from "@shellhub/design-system/primitives";
import { githubUrl } from "@/links";

const REPO = "shellhub-io/shellhub";

function compact(n: number): string {
  return n >= 1000 ? `${(n / 1000).toFixed(1).replace(/\.0$/, "")}k` : `${n}`;
}

/**
 * A button to the public repository that carries its star count when the GitHub API answers, and
 * reads plain "GitHub" when it does not.
 */
export function GithubStarsButton() {
  const [stars, setStars] = useState<number | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    fetch(`https://api.github.com/repos/${REPO}`, { signal: controller.signal })
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { stargazers_count?: number } | null) => {
        if (typeof d?.stargazers_count === "number")
          setStars(d.stargazers_count);
      })
      .catch(() => {});
    return () => controller.abort();
  }, []);

  return (
    <Button as="a" href={githubUrl} variant="surface" size="md">
      <GithubIcon className="mr-2 h-4 w-4" />
      {stars === null ? "GitHub" : `${compact(stars)} stars`}
    </Button>
  );
}
