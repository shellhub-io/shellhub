import type { Container } from "@/client";
import { validateLabel } from "./containerPolicySchema";
import { formatLabel, parseLabel } from "./labels";

/** The label Compose names a container's project with, up to its value. */
export const COMPOSE_PROJECT = "com.docker.compose.project=";

const COMPOSE = "com.docker.compose.";
const COMPOSE_SERVICE = "com.docker.compose.service=";
const MAX_SUGGESTIONS = 200;

const labelsOf = ({ labels }: Pick<Container, "labels">) =>
  Object.entries(labels ?? {}).map(formatLabel);

/** The containers that carry every label, each written key=value: all of them when there is none. */
export function coveredBy(
  labels: string[],
  containers: Container[],
): Container[] {
  return containers.filter((container) => {
    const carried = new Set(labelsOf(container));
    return labels.every((label) => carried.has(label));
  });
}

/** The Compose projects of the containers, sorted. */
export function projectsOf(containers: Container[]): string[] {
  return [...new Set(containers.map(({ project }) => project))]
    .filter(Boolean)
    .sort();
}

/**
 * The labels worth offering, sorted, up to two hundred. Of Compose's own only the project and the
 * service are kept: the rest change when a container is recreated.
 */
export function suggestedLabels(containers: Container[]): string[] {
  return [...new Set(containers.flatMap(labelsOf))]
    .filter(
      (label) =>
        !validateLabel(label) &&
        (!label.startsWith(COMPOSE) ||
          label.startsWith(COMPOSE_PROJECT) ||
          label.startsWith(COMPOSE_SERVICE)),
    )
    .sort()
    .slice(0, MAX_SUGGESTIONS);
}

/** The labels with this one added, in place of another for the same key. */
export function withLabel(labels: string[], label: string): string[] {
  const [key] = parseLabel(label);
  return [...labels.filter((other) => parseLabel(other)[0] !== key), label];
}
