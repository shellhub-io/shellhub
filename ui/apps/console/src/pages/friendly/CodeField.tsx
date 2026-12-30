import { useState, type SubmitEvent } from "react";
import { parsePairingCode } from "@/utils/pairingCode";

const LINK_MAX_LENGTH = 2048;

/**
 * Takes the code an agent prints, typed with or without its dash, or the whole link pasted, and
 * hands the bare code to onCode. Anything that is not a code cannot be sent.
 */
export default function CodeField({
  onCode,
}: {
  onCode: (code: string) => void;
}) {
  const [text, setText] = useState("");
  const code = parsePairingCode(text);

  const submit = (event: SubmitEvent) => {
    event.preventDefault();
    if (code) onCode(code);
  };

  return (
    <form onSubmit={submit} className="flex max-w-md gap-2">
      <input
        type="text"
        value={text}
        maxLength={LINK_MAX_LENGTH}
        onChange={(event) => setText(event.target.value)}
        aria-label="Code from the device"
        placeholder="XXXX-XXXX"
        autoComplete="off"
        autoCapitalize="characters"
        spellCheck={false}
        className="friendly-input min-w-0 flex-1 font-mono"
      />
      <button type="submit" className="friendly-button" disabled={!code}>
        Continue
      </button>
    </form>
  );
}
