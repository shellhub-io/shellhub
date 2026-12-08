import { cn } from "@shellhub/design-system/cn";
import { Callout } from "@shellhub/design-system/primitives";
import { apiErrorMessage } from "@/api/errors";

/**
 * Shows a failed request as an error callout with the console's message for its status, or
 * nothing while `error` is falsy, such as null or undefined. It keeps a bottom margin for its
 * usual place above a list; a caller in a spaced stack overrides it through `className`.
 */
export default function ApiErrorCallout({
  error,
  className,
}: {
  error: unknown;
  className?: string;
}) {
  if (!error) return null;

  return (
    <Callout variant="error" className={cn("mb-4", className)}>
      {apiErrorMessage(error)}
    </Callout>
  );
}
