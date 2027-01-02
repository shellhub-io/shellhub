import { TagIcon } from "@heroicons/react/24/outline";
import { DevicesIcon } from "@shellhub/design-system/primitives";
import { useState } from "react";
import { useTags } from "@/hooks/useTagRequests";
import { PickerBox, PickerPill, PickerRow, PolicyLabel } from "./formParts";
import { pickerTabClass } from "./policyStyles";

const MAX_TAGS = 3;

/**
 * Which devices a policy is about: every one, or those carrying any of up to three tags. With no tag
 * picked and all off, it is about none, which the server refuses.
 */
export type DeviceChoice = { all: boolean; tags: string[] };

/**
 * Picks the devices a policy is about. noun is what the form calls them, in the plural.
 */
export default function DevicesField({
  value,
  onChange,
  noun,
  hint,
}: {
  value: DeviceChoice;
  onChange: (next: DeviceChoice) => void;
  noun: "devices" | "hosts";
  hint: string;
}) {
  const { tags: known } = useTags();
  const [tab, setTab] = useState<"all" | "tags">(value.all ? "all" : "tags");

  const toggle = (tag: string) => {
    const picked = value.all ? [] : value.tags;
    if (picked.includes(tag))
      onChange({ all: false, tags: picked.filter((other) => other !== tag) });
    else if (picked.length < MAX_TAGS)
      onChange({ all: false, tags: [...picked, tag] });
  };

  let trigger = <span className="text-sm text-text-muted">Pick tags…</span>;
  if (value.all) {
    trigger = (
      <PickerPill icon={<DevicesIcon className="w-3.5 h-3.5" />}>
        All {noun}
      </PickerPill>
    );
  } else if (value.tags.length > 0) {
    trigger = (
      <>
        {value.tags.map((tag) => (
          <PickerPill key={tag} icon={<TagIcon className="w-3.5 h-3.5" />}>
            {tag}
          </PickerPill>
        ))}
      </>
    );
  }

  return (
    <div>
      <PolicyLabel hint={hint}>
        {noun[0].toUpperCase() + noun.slice(1)}
      </PolicyLabel>
      <PickerBox trigger={trigger}>
        {(close) => (
          <div className="p-2">
            <div className="flex gap-1 px-1 pb-2">
              {(["all", "tags"] as const).map((option) => (
                <button
                  key={option}
                  type="button"
                  className={pickerTabClass(tab === option)}
                  onClick={() => setTab(option)}
                >
                  {option === "all" ? "All" : "Tags"}
                </button>
              ))}
            </div>
            {tab === "all" ? (
              <PickerRow
                icon={<DevicesIcon className="w-4 h-4" />}
                label={`All ${noun}`}
                selected={value.all}
                onClick={() => {
                  onChange({ all: true, tags: [] });
                  close();
                }}
              />
            ) : (
              <div className="max-h-56 overflow-y-auto">
                {known.map(({ name }) => (
                  <PickerRow
                    key={name}
                    icon={<TagIcon className="w-4 h-4" />}
                    label={<span className="font-mono">{name}</span>}
                    selected={!value.all && value.tags.includes(name)}
                    onClick={() => toggle(name)}
                  />
                ))}
                {known.length === 0 && (
                  <p className="px-2 py-3 text-xs text-text-muted">
                    No tags in this namespace.
                  </p>
                )}
                <p className="px-2 pt-1 text-2xs text-text-muted">
                  Up to {MAX_TAGS} tags, any of them matches.
                </p>
              </div>
            )}
          </div>
        )}
      </PickerBox>
    </div>
  );
}
