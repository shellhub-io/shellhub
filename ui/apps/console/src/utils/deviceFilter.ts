import { z } from "zod";
import { validatePattern } from "@/utils/validation";
import { MAX_SELECTOR_TAGS } from "@/utils/tagSelector";

/**
 * deviceFilterFields is the Zod shape of the form fields that choose which devices a rule or key
 * applies to: every device, a hostname pattern, or a set of tags. Spread it into a form schema.
 */
export const deviceFilterFields = {
  filterOption: z.enum(["all", "hostname", "tags"]),
  hostname: z.string(),
  tags: z.array(z.string()),
};

/**
 * DeviceFilterValues holds the device filter fields of a form, inferred from deviceFilterFields.
 */
export type DeviceFilterValues = z.infer<
  z.ZodObject<typeof deviceFilterFields>
>;

/**
 * addDeviceFilterIssues adds the device filter's issues to a schema refinement: a hostname filter
 * needs a valid pattern, and a tags filter needs between one and MAX_SELECTOR_TAGS tags. Issues are
 * reported on the "hostname" and "tags" paths.
 */
export function addDeviceFilterIssues(
  values: DeviceFilterValues,
  ctx: z.RefinementCtx,
) {
  if (values.filterOption === "hostname") {
    const message = validatePattern(values.hostname, "Hostname");
    if (message) ctx.addIssue({ code: "custom", path: ["hostname"], message });
  }

  if (values.filterOption === "tags") addTagFilterIssues(values.tags, ctx);
}

/**
 * addTagFilterIssues adds the issues of a filter by tags to a schema refinement: it needs between
 * one and MAX_SELECTOR_TAGS tags, the most a rule's filter holds. Issues are reported on the
 * "tags" path.
 */
export function addTagFilterIssues(tags: string[], ctx: z.RefinementCtx) {
  if (tags.length === 0) {
    ctx.addIssue({
      code: "custom",
      path: ["tags"],
      message: "Select at least one tag",
    });
  } else if (tags.length > MAX_SELECTOR_TAGS) {
    ctx.addIssue({
      code: "custom",
      path: ["tags"],
      message: `You can select up to ${MAX_SELECTOR_TAGS} tags`,
    });
  }
}

/**
 * buildDeviceFilter turns the device filter fields into the request's filter, sending only the
 * chosen branch. The "all" choice is sent as the hostname pattern ".*", which the API reads as
 * any device.
 */
export function buildDeviceFilter(
  values: DeviceFilterValues,
): { hostname: string } | { tags: string[] } {
  if (values.filterOption === "hostname")
    return { hostname: values.hostname.trim() };
  if (values.filterOption === "tags") return { tags: values.tags };
  return { hostname: ".*" };
}
