import { CheckIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Link } from "react-router-dom";
import PageLoader from "@/components/common/PageLoader";
import Face from "@/components/friendly/Face";
import { useMissions } from "@/components/friendly/useMissions";
import { useAuthStore } from "@/stores/authStore";
import { useMissionsStore } from "@/stores/missionsStore";

/**
 * The missions in full: what each one is, the ones already done, and the way to the rest. They can
 * be taken out of the sidebar from here, and put back.
 */
export default function Missions() {
  const tenant = useAuthStore((s) => s.tenant) ?? "";
  const hidden = useMissionsStore((s) => s.hidden[tenant]) ?? false;
  const setHidden = useMissionsStore((s) => s.setHidden);
  const { missions, ready } = useMissions();
  const next = missions.find((mission) => !mission.done);

  if (!ready) return <PageLoader label="Loading missions" />;

  return (
    <div className="pb-8">
      <div className="mb-7 flex items-center gap-3.5 sm:gap-5 sm:pt-4 max-sm:[&>svg]:h-auto max-sm:[&>svg]:w-16">
        <Face size={76} />
        <div className="min-w-0">
          <h1 className="text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
            Missions
          </h1>
          <p className="mt-1.5 text-lg text-text-secondary">
            {next
              ? "Try these and you know ShellHub. They check themselves off."
              : "You did them all. Nice work."}
          </p>
        </div>
      </div>

      <ol className="grid gap-2.5">
        {missions.map((mission, index) => (
          <li
            key={mission.id}
            className={cn(
              "flex flex-wrap items-center gap-4 rounded-xl p-4",
              mission === next ? "friendly-mission-next" : "bg-card",
            )}
          >
            <span
              className={cn(
                "friendly-step-mark",
                mission.done && "friendly-step-done",
                "before:hidden",
              )}
            >
              {mission.done ? (
                <CheckIcon
                  className="h-5 w-5"
                  strokeWidth={2.5}
                  aria-label="Done"
                />
              ) : (
                index + 1
              )}
            </span>
            <div className="min-w-0 flex-1 basis-56">
              <p
                className={cn(
                  "text-lg font-semibold leading-snug",
                  mission.done ? "text-text-secondary" : "text-text-primary",
                )}
              >
                {mission.title}
              </p>
              {!mission.done && (
                <p className="text-text-secondary">{mission.more}</p>
              )}
            </div>
            {!mission.done && (
              <Link
                to={mission.to}
                className="friendly-button"
                data-tone={mission === next ? "go" : "sheet"}
              >
                {mission.action}
              </Link>
            )}
          </li>
        ))}
      </ol>

      <button
        type="button"
        onClick={() => setHidden(tenant, !hidden)}
        className="mt-6 font-medium text-text-muted hover:text-text-primary hover:underline"
      >
        {hidden ? "Show in the sidebar" : "Hide from the sidebar"}
      </button>
    </div>
  );
}
