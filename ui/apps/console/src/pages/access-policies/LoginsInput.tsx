import { CommandLineIcon, XMarkIcon } from "@heroicons/react/24/outline";
import { IconButton } from "@shellhub/design-system/primitives";
import { useRef, useState, type KeyboardEvent } from "react";
import { ANY_LOGIN, isAnyLogin } from "./usePolicyForm";

/**
 * The logins a policy covers: any, until restricted to a list typed one by one. Emptying the list
 * goes back to any.
 */
export default function LoginsInput({
  values,
  onChange,
}: {
  values: string[];
  onChange: (next: string[]) => void;
}) {
  const [draft, setDraft] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);
  const any = isAnyLogin(values);

  const commit = (raw: string): boolean => {
    const token = raw.trim();
    setDraft("");
    if (!values.includes(token) && token) onChange([...values, token]);
    return !!token;
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      commit(draft);
      return;
    }

    if (e.key === "Backspace" && draft === "" && values.length > 0) {
      onChange(values.slice(0, -1));
    }
  };

  if (any) {
    return (
      <div className="flex items-center gap-2 min-h-[44px] px-3 py-2 bg-card border border-border rounded-lg">
        <span className="inline-flex items-center gap-1.5 px-2 py-0.5 text-xs rounded-md bg-primary/10 text-primary">
          <CommandLineIcon className="w-3.5 h-3.5" /> Any login
        </span>
        <button
          type="button"
          onClick={() => {
            onChange([]);
            requestAnimationFrame(() => inputRef.current?.focus());
          }}
          className="ml-auto text-xs text-primary hover:underline"
        >
          Restrict…
        </button>
      </div>
    );
  }

  return (
    <div className="flex flex-wrap gap-1.5 min-h-[42px] px-3 py-2 bg-card border border-border rounded-lg cursor-text transition-all focus-within:border-primary/50 focus-within:ring-1 focus-within:ring-primary/20">
      {values.map((v) => (
        <span
          key={v}
          className="inline-flex items-center gap-1 px-2 py-0.5 bg-primary/10 text-primary text-xs rounded-md font-medium"
        >
          {v}
          <IconButton
            size="sm"
            aria-label={`Remove ${v}`}
            onClick={(e) => {
              e.stopPropagation();
              const next = values.filter((x) => x !== v);
              onChange(next.length === 0 ? ANY_LOGIN : next);
            }}
          >
            <XMarkIcon className="w-3 h-3" strokeWidth={2} />
          </IconButton>
        </span>
      ))}
      <input
        ref={inputRef}
        type="text"
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={handleKeyDown}
        onBlur={() => {
          const committed = commit(draft);
          if (!committed && values.length === 0) onChange(ANY_LOGIN);
        }}
        placeholder={
          values.length === 0
            ? "type a unix login + Enter (e.g. deploy, root)"
            : ""
        }
        className="flex-1 min-w-[120px] bg-transparent text-sm text-text-primary placeholder:text-text-secondary outline-none"
      />
    </div>
  );
}
