import { Button } from "@shellhub/design-system/primitives";
import { GithubStarsButton } from "@/components/GithubStarsButton";
import { selfHostCommunity } from "@/links";
import { useLocale } from "@/components/Locale";
import { m } from "@/paraglide/messages";

/**
 * The open-source edition's card: what it is, the three facts that matter next to the paid
 * plans, and the way to it. The GitHub button carries the repository's star count when the
 * GitHub API answers, and reads plain "GitHub" when it does not.
 */
export function CommunityCard() {
  const locale = useLocale();
  return (
    <div className="mt-6 grid gap-6 rounded-xl border border-border bg-card p-6 sm:px-8 lg:grid-cols-[minmax(0,1.1fr)_minmax(0,1.3fr)_auto] lg:items-center">
      <div>
        <div className="flex items-center gap-3">
          <h3 className="text-lg font-bold">Community</h3>
          <span className="font-mono text-[11px] text-text-muted">
            {m.pricing_community_meta({}, { locale })}
          </span>
        </div>
        <p className="mt-1 text-sm leading-relaxed text-text-secondary">
          {m.pricing_community_body({}, { locale })}
        </p>
      </div>
      <dl className="grid grid-cols-3 gap-4 border-border text-sm lg:border-l lg:pl-8">
        <div>
          <dt className="text-text-muted">
            {m.pricing_community_devices({}, { locale })}
          </dt>
          <dd className="font-semibold text-text-primary">
            {m.pricing_community_no_limit({}, { locale })}
          </dd>
        </div>
        <div>
          <dt className="text-text-muted">
            {m.pricing_community_fee({}, { locale })}
          </dt>
          <dd className="font-semibold text-text-primary">
            {m.pricing_community_none({}, { locale })}
          </dd>
        </div>
        <div>
          <dt className="text-text-muted">
            {m.pricing_community_support({}, { locale })}
          </dt>
          <dd className="font-semibold text-text-primary">
            {m.pricing_community_support_value({}, { locale })}
          </dd>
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
          {m.pricing_community_install({}, { locale })}
        </Button>
      </div>
    </div>
  );
}
