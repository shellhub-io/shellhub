import { z } from "zod";
import type { ContainerPolicy, ContainerPolicyRequest } from "@/client";
import { validateName } from "@/utils/validation";
import { formatLabel, parseLabel } from "./labels";

const MAX_LABELS = 64;
const MAX_LABEL_LENGTH = 255;

/**
 * The operations a container policy may grant besides viewing, each with what it lets someone do.
 */
export const OPERATIONS = [
  { value: "exec", label: "Exec", description: "Run commands, copy files" },
  { value: "operate", label: "Operate", description: "Start, stop, restart" },
  {
    value: "manage",
    label: "Manage",
    description: "Create and remove, and all of Operate",
  },
] as const;

/**
 * An operation a container policy may grant. View is always granted and is not one of them.
 */
export type Operation = (typeof OPERATIONS)[number]["value"];

/**
 * Checks one label as typed, key=value, returning the message to show or null. The value may be
 * empty and may hold more equals signs; the key may not.
 */
export function validateLabel(label: string): string | null {
  const [key, value] = parseLabel(label);
  if (!key || !label.includes("=")) return "Write a label as key=value";
  if (key.length > MAX_LABEL_LENGTH || value.length > MAX_LABEL_LENGTH)
    return `A key and a value have up to ${MAX_LABEL_LENGTH} characters each`;
  return null;
}

/**
 * Validates the container policy form: the name, hosts as every one or one to three tags, up to 100 source
 * IPs and up to 64 labels with no key repeated. It leaves the syntax of each label to validateLabel.
 */
export const containerPolicySchema = z
  .object({
    name: z.string().superRefine((value, ctx) => {
      const message = validateName(value);
      if (message) ctx.addIssue({ code: "custom", message });
    }),
    subject: z.object({
      type: z.enum(["all-members", "role", "user", "api-key"]),
      values: z.array(z.string()),
    }),
    hosts: z
      .object({ all: z.boolean(), tags: z.array(z.string()).max(3) })
      .refine(({ all, tags }) => all || tags.length > 0, "Pick a tag"),
    sourceIp: z.array(z.string()).max(100),
    labels: z
      .array(z.string())
      .max(MAX_LABELS, `A policy has up to ${MAX_LABELS} labels`),
    operations: z.array(
      z.custom<Operation>((picked) =>
        OPERATIONS.some(({ value }) => value === picked),
      ),
    ),
    hostAccess: z.boolean(),
  })
  .superRefine(({ labels }, ctx) => {
    const keys = labels.map((label) => parseLabel(label)[0]);
    const repeated = keys.find((key, index) => keys.indexOf(key) !== index);
    if (repeated) {
      ctx.addIssue({
        code: "custom",
        path: ["labels"],
        message: `A container has one value for ${repeated}, so asking for two matches none`,
      });
    }
  });

/**
 * What the form holds. labels are as typed, key=value, and hosts is every one or up to three tags.
 */
export type ContainerPolicyFormValues = z.infer<typeof containerPolicySchema>;

/**
 * What the form starts as: the policy being edited, or a new one that lets everyone view and nothing else.
 */
export function buildContainerPolicyDefaults(
  policy: ContainerPolicy | null,
): ContainerPolicyFormValues {
  return {
    name: policy?.name ?? "",
    subject: policy?.subject ?? { type: "all-members", values: [] },
    hosts: {
      all: policy?.filter.all ?? true,
      tags: policy?.filter.tags.map((tag) => tag.name) ?? [],
    },
    sourceIp: policy?.source_ip ?? [],
    labels: Object.entries(policy?.labels ?? {}).map(formatLabel),
    operations: policy?.operations ?? [],
    hostAccess: policy?.host_access ?? false,
  };
}

/**
 * Whether host access means anything for these operations: only exec and manage enter or create
 * containers.
 */
export function offersHostAccess(operations: Operation[]): boolean {
  return operations.includes("exec") || operations.includes("manage");
}

/**
 * Builds the request that creates or replaces the policy. Host access is dropped where it means
 * nothing, so turning exec off and on again later does not bring it back unseen.
 */
export function buildContainerPolicyBody(
  values: ContainerPolicyFormValues,
): ContainerPolicyRequest {
  return {
    name: values.name.trim(),
    subject: values.subject,
    filter: values.hosts.all ? { all: true } : { tags: values.hosts.tags },
    source_ip: values.sourceIp,
    labels: Object.fromEntries(values.labels.map(parseLabel)),
    operations: values.operations,
    host_access: values.hostAccess && offersHostAccess(values.operations),
  };
}
