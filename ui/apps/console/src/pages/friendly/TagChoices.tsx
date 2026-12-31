import { useState } from "react";
import Choices from "@/components/friendly/Choices";
import { useTags } from "@/hooks/useTagRequests";
import { tagNameProblem } from "@/utils/tagName";

/**
 * How many tags the server lets a device have.
 */
export const MAX_DEVICE_TAGS = 3;

/**
 * Picks up to three tags among the namespace's, or new ones typed in, which are only names until the
 * caller saves them.
 */
export default function TagChoices({
  value,
  onChange,
}: {
  value: string[];
  onChange: (tags: string[]) => void;
}) {
  const { tags } = useTags();
  const [made, setMade] = useState<string[]>([]);
  const [draft, setDraft] = useState("");
  const names = [
    ...new Set([...tags.map(({ name }) => name), ...value, ...made]),
  ];
  const full = value.length >= MAX_DEVICE_TAGS;
  const typed = draft.trim();
  const problem = typed ? tagNameProblem(typed) : null;

  const add = () => {
    if (!typed || problem || full) return;
    setMade([...made, typed]);
    if (!value.includes(typed)) onChange([...value, typed]);
    setDraft("");
  };

  return (
    <>
      {names.length > 0 && (
        <Choices
          choices={names.map((name) => ({
            value: name,
            label: name,
            disabled: full && !value.includes(name),
          }))}
          isPicked={(name) => value.includes(name)}
          onPick={(name) =>
            onChange(
              value.includes(name)
                ? value.filter((other) => other !== name)
                : [...value, name],
            )
          }
        />
      )}
      <div className="mt-2.5 flex gap-2">
        <input
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== "Enter") return;
            event.preventDefault();
            add();
          }}
          disabled={full}
          aria-label="New tag"
          placeholder="New tag"
          autoComplete="off"
          spellCheck={false}
          className="friendly-input min-w-0 flex-1 disabled:opacity-60"
        />
        <button
          type="button"
          className="friendly-button"
          disabled={!typed || problem !== null || full}
          onClick={add}
        >
          Add
        </button>
      </div>
      <p className="mt-1.5 text-sm text-text-muted">
        {problem && !problem.incomplete
          ? `${problem.hint}.`
          : `Up to ${MAX_DEVICE_TAGS} tags, with letters and numbers.`}
      </p>
    </>
  );
}
