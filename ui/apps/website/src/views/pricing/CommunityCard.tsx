import { Button } from "@shellhub/design-system/primitives";
import { GithubStarsButton } from "@/components/GithubStarsButton";
import { selfHostCommunity } from "@/links";

/**
 * The open-source edition's card: what it is, the three facts that matter next to the paid
 * plans, and the way to it. The GitHub button carries the repository's star count when the
 * GitHub API answers, and reads plain "GitHub" when it does not.
 */
export function CommunityCard() {
  return (
    <div className="mt-6 grid gap-6 rounded-xl border border-border bg-card p-6 sm:px-8 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1.3fr)_auto] lg:items-center">
      <div>
        <div className="flex items-center gap-3">
          <h3 className="text-lg font-bold">Community</h3>
          <span className="font-mono text-[11px] text-text-muted">
            self-hosted · free
          </span>
        </div>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          ShellHub&apos;s open-source edition, under the Apache 2.0 license. Run
          it yourself with Docker.
        </p>
      </div>
      <dl className="grid grid-cols-3 gap-4 border-border text-sm lg:border-l lg:pl-8">
        <div>
          <dt className="text-text-muted">Devices</dt>
          <dd className="font-semibold text-text-primary">No limit</dd>
        </div>
        <div>
          <dt className="text-text-muted">Fee</dt>
          <dd className="font-semibold text-text-primary">None</dd>
        </div>
        <div>
          <dt className="text-text-muted">Support</dt>
          <dd className="font-semibold text-text-primary">Community</dd>
        </div>
      </dl>
      <div className="flex shrink-0 gap-3">
        <GithubStarsButton />
        <Button
          as="a"
          href={selfHostCommunity.href}
          variant="surface"
          size="md"
        >
          Install it
        </Button>
      </div>
    </div>
  );
}
