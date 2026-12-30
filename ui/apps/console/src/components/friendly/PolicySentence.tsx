import type { PolicyWords } from "./policyWords";

/**
 * A policy's words set as a sentence, with who, where and as whom in bold.
 */
export default function PolicySentence({ words }: { words: PolicyWords }) {
  return (
    <>
      <b className="font-semibold">
        <bdi>{words.who}</bdi>
      </b>{" "}
      {words.can} <b className="font-semibold">{words.where}</b> as{" "}
      <b className="font-semibold">{words.as}</b>
    </>
  );
}
