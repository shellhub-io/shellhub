import type { Container } from "@/client";
import { formatRelative } from "@/utils/date";

/**
 * A container's state in words, with since when, as in "Started 3 hours ago" or "Exited (137) 2 days
 * ago".
 */
export function containerState({
  state,
  exit_code: exitCode,
  started_at: startedAt,
  finished_at: finishedAt,
}: Pick<
  Container,
  "state" | "exit_code" | "started_at" | "finished_at"
>): string {
  if (state === "running")
    return startedAt ? `Started ${formatRelative(startedAt)}` : "Running";
  if (state === "exited")
    return `Exited (${exitCode})${finishedAt ? ` ${formatRelative(finishedAt)}` : ""}`;
  return `${state[0]?.toUpperCase() ?? ""}${state.slice(1)}`;
}
