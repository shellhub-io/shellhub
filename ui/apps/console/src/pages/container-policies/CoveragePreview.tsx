import { EyeIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Spinner } from "@shellhub/design-system/primitives";
import type { ReactNode } from "react";
import { coveredBy } from "./labelMatching";
import type { useVisibleContainers } from "./useVisibleContainers";

const SHOWN = 8;

/**
 * Which of the namespace's containers the labels cover now.
 */
export default function CoveragePreview({
  labels,
  visible,
}: {
  labels: string[];
  visible: ReturnType<typeof useVisibleContainers>;
}) {
  const { containers, isLoading, failed, isCut } = visible;
  const hosts = new Set(containers.map((c) => c.device_uid)).size;
  const covered = coveredBy(labels, containers);

  let summary: ReactNode;
  if (isLoading) {
    summary = "Reading the containers";
  } else if (failed) {
    summary = "No preview: the containers could not be read.";
  } else {
    summary = (
      <>
        Covers{" "}
        <strong className="font-semibold text-text-primary">
          {covered.length} {covered.length === 1 ? "container" : "containers"}
        </strong>{" "}
        now, of the {isCut && "first "}
        {containers.length} on {hosts} {hosts === 1 ? "host" : "hosts"}
      </>
    );
  }

  return (
    <div className="rounded-lg border border-border bg-surface/60 px-3 py-2.5 text-xs text-text-muted">
      <output className="flex items-center gap-2">
        {isLoading ? (
          <Spinner size="xs" />
        ) : (
          <EyeIcon className="w-4 h-4 shrink-0" />
        )}
        <span>{summary}</span>
      </output>
      {covered.length > 0 && (
        <ul
          aria-label="Covered containers"
          className="mt-2 flex flex-wrap gap-1.5"
        >
          {covered
            .slice(0, SHOWN)
            .map(
              ({ id, name, state, device_uid: uid, device_name: device }) => (
                <li
                  key={`${uid} ${id}`}
                  className="inline-flex items-center gap-1.5 rounded-md border border-border bg-card px-2 py-0.5"
                >
                  <span
                    className={cn(
                      "w-1.5 h-1.5 rounded-full",
                      state === "running"
                        ? "bg-accent-green"
                        : "bg-border-light",
                    )}
                  />
                  <span className="text-text-primary">{name}</span> {device}
                </li>
              ),
            )}
          {covered.length > SHOWN && (
            <li className="px-1 py-0.5">and {covered.length - SHOWN} more</li>
          )}
        </ul>
      )}
    </div>
  );
}
