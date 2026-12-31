/**
 * One choice in a row of Choices. detail is a short aside after the label, such as a count.
 */
export interface Choice<T> {
  value: T;
  label: string;
  detail?: string;
  disabled?: boolean;
}

/**
 * A row of chips to pick from, each pressed while picked. It holds no state: onPick gets the value
 * clicked, picked or not, and the caller decides whether that replaces, adds or removes.
 */
export default function Choices<T extends string | number | null>({
  choices,
  isPicked,
  onPick,
}: {
  choices: Choice<T>[];
  isPicked: (value: T) => boolean;
  onPick: (value: T) => void;
}) {
  return (
    <div className="-m-1 flex max-h-60 flex-wrap gap-2 overflow-y-auto p-1">
      {choices.map(({ value, label, detail, disabled }) => (
        <button
          key={String(value)}
          type="button"
          aria-pressed={isPicked(value)}
          disabled={disabled}
          onClick={() => onPick(value)}
          className="friendly-chip max-w-full disabled:opacity-50"
        >
          <span className="truncate">{label}</span>
          {detail && (
            <span className="font-normal text-text-muted">{detail}</span>
          )}
        </button>
      ))}
    </div>
  );
}
