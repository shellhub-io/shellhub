import { apiErrorMessage, isSdkError } from "@/api/errors";

/**
 * A server's reason as a sentence: capitalized, and with its period.
 */
export function sentence(reason: string): string {
  return `${reason[0].toUpperCase()}${reason.slice(1)}.`;
}

/** Whether the server wants this browser's SSH key registered first. */
export function isUnregistered(error: unknown): boolean {
  return isSdkError(error) && error.status === 428;
}

/**
 * What to show when a device's containers cannot be read or acted on: the server's reason as a
 * sentence for a 403, 404, 409, 428 or 429 that carries one, and apiErrorMessage's text for any other
 * error.
 */
export function containerErrorMessage(error: unknown): string {
  if (
    isSdkError(error) &&
    [403, 404, 409, 428, 429].includes(error.status) &&
    typeof error.message === "string" &&
    error.message
  ) {
    return sentence(error.message);
  }
  return apiErrorMessage(error);
}
