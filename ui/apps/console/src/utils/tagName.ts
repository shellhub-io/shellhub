import { isSdkError } from "@/api/errors";

const ALLOWED_CHARACTERS = /^[a-zA-Z0-9._-]*$/;

const ONLY_DOTS = /^\.+$/;

const MAX_LENGTH = 64;

const MAX_REF_LENGTH = 255;

type TagNameProblem = { hint: string; incomplete: boolean };

function nameProblem(name: string, maxLength: number): TagNameProblem | null {
  if (name.length === 0) {
    return { hint: "At least 1 character", incomplete: true };
  }
  if (name.length > maxLength) {
    return { hint: `At most ${maxLength} characters`, incomplete: false };
  }
  if (!ALLOWED_CHARACTERS.test(name)) {
    return {
      hint: "Only letters, numbers, dots, dashes and underscores",
      incomplete: false,
    };
  }
  if (ONLY_DOTS.test(name)) {
    return { hint: "Cannot be only dots", incomplete: false };
  }
  return null;
}

/**
 * What keeps a new tag name from being well-formed, or null when it is: 1 to 64 characters, each a
 * letter, a number, a dot, a dash or an underscore, and not all of them dots, the format the API
 * checks when it creates or renames a tag. hint is the text to show the user as is. Length is
 * checked first. incomplete is true only for the empty name, which typing more can make
 * well-formed. The caller trims the name. A well-formed name can still be refused by the API, as a
 * duplicate or a tag over a limit.
 */
export function tagNameProblem(name: string): TagNameProblem | null {
  return nameProblem(name, MAX_LENGTH);
}

/**
 * What keeps name from being attached to a device, in the shape tagNameProblem answers. A name in
 * known is an existing tag and has no problem. Any other name is new when known holds every tag of
 * the namespace (complete), and checked as tagNameProblem does. When known is only a first page, the
 * name may be an existing tag named before the 64 character rule, so it is checked against the 255
 * characters the API accepts for a reference, and the API decides whether the tag exists.
 */
export function attachableTagProblem(
  name: string,
  known: string[],
  complete: boolean,
): TagNameProblem | null {
  if (known.includes(name)) return null;
  return nameProblem(name, complete ? MAX_LENGTH : MAX_REF_LENGTH);
}

const TAG_LIMIT_MESSAGES: Record<string, string> = {
  "tag limit reached": "This holds as many tags as it can. Remove one first.",
  "namespace tag limit reached":
    "The namespace holds as many tags as it can. Delete one first.",
};

/**
 * What to show when adding a tag failed on a tag limit, or null for any other failure. The API
 * answers 403 both for a limit and for a role that cannot add tags, so only the message tells
 * them apart.
 */
export function tagLimitMessage(err: unknown): string | null {
  if (!isSdkError(err) || err.status !== 403) return null;
  if (typeof err.message !== "string") return null;
  return Object.hasOwn(TAG_LIMIT_MESSAGES, err.message)
    ? TAG_LIMIT_MESSAGES[err.message]
    : null;
}
