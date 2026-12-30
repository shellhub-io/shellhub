import { CheckIcon } from "@heroicons/react/24/outline";
import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { useAuthStore } from "@/stores/authStore";
import { useMissionsStore } from "@/stores/missionsStore";
import { useMissions } from "./useMissions";

const CHEER_MS = 6000;

/**
 * The missions in the sidebar: a ring with how many are done and the next one. When one gets done
 * while the user is around, it says so for a few seconds. It goes away once all are done, or when
 * the user hides them on their page.
 */
export default function MissionCard({
  current,
  onClick,
}: {
  current: boolean;
  onClick: () => void;
}) {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const hidden = useMissionsStore((s) => s.hidden[tenant]) ?? false;
  const { missions, ready } = useMissions();
  const done = missions.filter((mission) => mission.done);
  const next = missions.find((mission) => !mission.done);
  const count = ready ? done.length : null;
  const [seen, setSeen] = useState<{ tenant: string; ids: string[] } | null>(
    null,
  );
  const [cheer, setCheer] = useState<string | null>(null);

  if (
    count !== null &&
    (seen?.tenant !== tenant || seen.ids.length !== count)
  ) {
    const fresh =
      seen?.tenant === tenant
        ? done.find((mission) => !seen.ids.includes(mission.id))
        : undefined;
    setSeen({ tenant, ids: done.map((mission) => mission.id) });
    setCheer(fresh?.title ?? null);
  }

  useEffect(() => {
    if (!cheer) return;
    const timer = setTimeout(() => setCheer(null), CHEER_MS);
    return () => clearTimeout(timer);
  }, [cheer]);

  if (count === null || missions.length === 0 || hidden) return null;
  if (!next && !cheer) return null;

  return (
    <Link
      to="/missions"
      onClick={onClick}
      aria-current={current ? "page" : undefined}
      className="friendly-mission-card"
      data-cheer={cheer ? true : undefined}
    >
      <span
        className="friendly-ring"
        style={{
          background: `conic-gradient(rgb(var(${cheer ? "--f-good" : "--f-go"})) ${(count / missions.length) * 100}%, rgb(var(--c-border-light)) 0)`,
        }}
      >
        <span>
          {cheer ? (
            <CheckIcon className="h-5 w-5" strokeWidth={2.5} />
          ) : (
            `${count}/${missions.length}`
          )}
        </span>
      </span>
      <span className="min-w-0" aria-live="polite">
        <b className="block font-semibold text-text-primary">
          {cheer ? "Mission done!" : "Missions"}
        </b>
        <span className="block text-sm leading-snug text-text-secondary">
          {cheer ?? next?.title}
        </span>
      </span>
    </Link>
  );
}
