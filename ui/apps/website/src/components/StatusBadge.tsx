import { cn } from "@shellhub/design-system/cn";
import { useEffect, useState } from "react";
import { useLocale } from "@/components/useLocale";
import { statusPage } from "@/links";
import { m } from "@/paraglide/messages";

type Health = "unknown" | "operational" | "degraded" | "offline";

const LABEL: Record<Health, typeof m.status_unknown> = {
  unknown: m.status_unknown,
  operational: m.status_operational,
  degraded: m.status_degraded,
  offline: m.status_offline,
};

const DOT: Record<Health, string> = {
  unknown: "bg-text-secondary",
  operational: "bg-accent-green",
  degraded: "bg-accent-yellow",
  offline: "bg-accent-red",
};

const CACHE_KEY = "status-page-health";
const CACHE_MS = 60_000;

interface OverallStatus {
  name?: string;
  isOperationalState?: boolean;
}

function healthOf(status: OverallStatus | undefined): Health {
  if (!status) return "unknown";
  if (status.isOperationalState) return "operational";
  return status.name === "Offline" ? "offline" : "degraded";
}

function cached(): Health | null {
  try {
    const raw = sessionStorage.getItem(CACHE_KEY);
    if (!raw) return null;
    const { health, at } = JSON.parse(raw) as { health: Health; at: number };
    return Date.now() - at < CACHE_MS ? health : null;
  } catch {
    return null;
  }
}

function remember(health: Health) {
  try {
    sessionStorage.setItem(
      CACHE_KEY,
      JSON.stringify({ health, at: Date.now() }),
    );
  } catch {
    return;
  }
}

async function load(signal: AbortSignal): Promise<Health> {
  const hit = cached();
  if (hit) return hit;
  const response = await fetch(statusPage.overview, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: "{}",
    signal,
  });
  if (!response.ok) throw new Error(`status page answered ${response.status}`);
  const data = (await response.json()) as { overallStatus?: OverallStatus };
  const health = healthOf(data.overallStatus);
  remember(health);
  return health;
}

/**
 * StatusBadge links the status page and shows the service's overall state, read in the browser
 * from the status page's public overview. Until the answer arrives, or when the request fails,
 * it shows a neutral "System status", in the page's language, rather than a state it has not seen.
 */
export function StatusBadge() {
  const locale = useLocale();
  const [health, setHealth] = useState<Health>("unknown");

  useEffect(() => {
    const controller = new AbortController();
    load(controller.signal)
      .then(setHealth)
      .catch(() => {});
    return () => controller.abort();
  }, []);

  return (
    <a
      href={statusPage.url}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex items-center gap-2 rounded-full border border-border px-3 py-1 text-2xs font-mono text-text-secondary transition-colors hover:border-primary/50 hover:text-text-primary"
    >
      <span
        className={cn("h-2 w-2 rounded-full", DOT[health])}
        aria-hidden="true"
      />
      {LABEL[health]({}, { locale })}
    </a>
  );
}
