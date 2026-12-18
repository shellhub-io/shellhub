import { useState } from "react";
import { flushSync } from "react-dom";
import { XMarkIcon } from "@heroicons/react/24/outline";
import { IconButton } from "@shellhub/design-system/primitives";
import {
  MAX_TAG_VALUE_LENGTH,
  formatTagSelector,
  parseTagSelector,
} from "@/utils/tagSelector";

/**
 * The optional value of each picked tag in a rule that selects devices by tag. A tag matches any
 * value until the user asks to match one, so no input shows for it until then. Asking opens a
 * focused input; a tag the rule already selects by value starts with its input open. Clearing the
 * input matches any value again, and the input stays open until the user closes it. entries holds
 * the API's form: the name alone, or `name=value`. mode "set" words the controls for a value given
 * to a device, as a provisioning key does, rather than one a rule matches.
 */
export default function TagValueInputs({
  id,
  entries,
  onChange,
  mode = "match",
}: {
  id: string;
  entries: string[];
  onChange: (entries: string[]) => void;
  mode?: "match" | "set";
}) {
  const words =
    mode === "set"
      ? {
          open: "Set a value for",
          close: "Set no value for",
          empty: "No value",
        }
      : {
          open: "Match a value of",
          close: "Match any value of",
          empty: "Any value",
        };
  const [opened, setOpened] = useState<string[]>([]);
  const picked = entries.map(parseTagSelector);
  const isOpen = (name: string, value: string | undefined) =>
    value !== undefined || opened.includes(name);

  const setValue = (name: string, value: string | undefined) =>
    onChange(
      entries.map((entry, i) =>
        picked[i].name === name ? formatTagSelector({ name, value }) : entry,
      ),
    );

  const open = picked.filter(({ name, value }) => isOpen(name, value));
  const closed = picked.filter(({ name, value }) => !isOpen(name, value));

  if (picked.length === 0) return null;

  return (
    <div className="mt-2 space-y-1.5">
      {open.length > 0 && (
        <ul className="space-y-1.5" aria-label="Tag values">
          {open.map(({ name, value }) => (
            <li key={name} className="flex items-center gap-2">
              <label
                htmlFor={`${id}-value-${name}`}
                className="w-1/3 truncate text-xs font-mono text-text-secondary"
              >
                {name} =
              </label>
              <input
                id={`${id}-value-${name}`}
                value={value ?? ""}
                maxLength={MAX_TAG_VALUE_LENGTH}
                placeholder={words.empty}
                onChange={(e) => {
                  if (!opened.includes(name)) setOpened([...opened, name]);
                  setValue(
                    name,
                    e.target.value === "" ? undefined : e.target.value,
                  );
                }}
                className="flex-1 min-w-0 px-2 py-1 bg-card border border-border rounded-md text-sm font-mono text-text-primary placeholder:text-text-secondary outline-none focus:border-primary"
              />
              <IconButton
                size="sm"
                aria-label={`${words.close} ${name}`}
                title={words.empty}
                onClick={() => {
                  setOpened(opened.filter((n) => n !== name));
                  setValue(name, undefined);
                }}
              >
                <XMarkIcon className="w-3.5 h-3.5" strokeWidth={2} />
              </IconButton>
            </li>
          ))}
        </ul>
      )}
      {closed.length > 0 && (
        <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-2xs text-text-muted">
          <span>{words.open}</span>
          {closed.map(({ name }) => (
            <button
              key={name}
              type="button"
              aria-label={`${words.open} ${name}`}
              onClick={() => {
                flushSync(() => setOpened([...opened, name]));
                document.getElementById(`${id}-value-${name}`)?.focus();
              }}
              className="font-mono text-primary hover:underline"
            >
              {name}
            </button>
          ))}
        </p>
      )}
    </div>
  );
}
