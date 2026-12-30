import { PlusIcon, XMarkIcon } from "@heroicons/react/24/outline";
import { IconButton } from "@shellhub/design-system/primitives";
import { useId, useState, type KeyboardEvent } from "react";
import { PolicyLabel } from "@/components/policies/formParts";
import { validateLabel } from "./containerPolicySchema";
import { COMPOSE_PROJECT, withLabel } from "./labelMatching";

const MAX_PROJECTS = 8;

/**
 * The Docker labels a container must carry for the policy to cover it. A label enters with Enter, a
 * comma or on leaving the field. onDraftError reports whether what is typed is not a label yet, so
 * the form does not save without it. projects are offered as buttons and suggestions as completions of
 * what is typed.
 */
export default function LabelsInput({
  values,
  onChange,
  onDraftError,
  error,
  projects,
  suggestions,
}: {
  values: string[];
  onChange: (labels: string[]) => void;
  onDraftError: (invalid: boolean) => void;
  error?: string;
  projects: string[];
  suggestions: string[];
}) {
  const id = useId();
  const [draft, setDraft] = useState("");
  const [draftError, setDraftError] = useState<string | null>(null);
  const message = draftError ?? error;
  const offered = projects
    .filter((project) => !values.includes(COMPOSE_PROJECT + project))
    .slice(0, MAX_PROJECTS);

  const type = (text: string) => {
    setDraft(text);
    setDraftError(null);
    onDraftError(!!text.trim() && validateLabel(text.trim()) !== null);
  };

  const commit = () => {
    const label = draft.trim();
    if (!label) return;
    const problem = validateLabel(label);
    if (problem) {
      setDraftError(problem);
      return;
    }
    if (!values.includes(label)) onChange([...values, label]);
    type("");
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      commit();
    } else if (e.key === "Backspace" && draft === "" && values.length > 0) {
      onChange(values.slice(0, -1));
    }
  };

  return (
    <div>
      <label htmlFor={id}>
        <PolicyLabel hint="A container must carry every label here. With none, the policy covers every container.">
          Containers
        </PolicyLabel>
      </label>
      <div className="flex flex-wrap gap-1.5 min-h-[42px] px-3 py-2 bg-card border border-border rounded-lg cursor-text transition-all focus-within:border-primary/50 focus-within:ring-1 focus-within:ring-primary/20">
        {values.map((label) => (
          <span
            key={label}
            className="inline-flex items-center gap-1 px-2 py-0.5 bg-accent-cyan/10 text-accent-cyan text-xs rounded-md font-mono break-all"
          >
            {label}
            <IconButton
              size="sm"
              aria-label={`Remove ${label}`}
              onClick={() => onChange(values.filter((v) => v !== label))}
            >
              <XMarkIcon className="w-3 h-3" strokeWidth={2} />
            </IconButton>
          </span>
        ))}
        <input
          id={id}
          type="text"
          list={`${id}-labels`}
          value={draft}
          onChange={(e) => type(e.target.value)}
          onKeyDown={handleKeyDown}
          onBlur={commit}
          aria-invalid={message ? true : undefined}
          aria-describedby={message ? `${id}-error` : undefined}
          placeholder={values.length === 0 ? `${COMPOSE_PROJECT}shop` : ""}
          autoComplete="off"
          spellCheck={false}
          className="flex-1 min-w-[160px] bg-transparent text-sm font-mono text-text-primary placeholder:text-text-muted outline-none"
        />
        <datalist id={`${id}-labels`}>
          {suggestions
            .filter((label) => !values.includes(label))
            .map((label) => (
              <option key={label}>{label}</option>
            ))}
        </datalist>
      </div>
      {message ? (
        <p id={`${id}-error`} className="mt-1.5 text-xs text-accent-red">
          {message}
        </p>
      ) : (
        <p className="mt-1.5 text-xs text-text-muted">
          Compose labels each container with its project, as in{" "}
          <code className="font-mono">{COMPOSE_PROJECT}shop</code>.
        </p>
      )}
      {offered.length > 0 && (
        <div className="mt-2 flex flex-wrap items-center gap-1.5 text-xs text-text-muted">
          On your hosts:
          {offered.map((project) => (
            <button
              key={project}
              type="button"
              onClick={() =>
                onChange(withLabel(values, COMPOSE_PROJECT + project))
              }
              className="inline-flex items-center gap-1 rounded-md border border-border bg-card px-2 py-0.5 text-text-secondary hover:text-text-primary hover:border-border-light"
            >
              <PlusIcon className="w-3 h-3" strokeWidth={2} />
              project {project}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
