import CopyButton from "@/components/common/CopyButton";
import FieldLabel from "@/components/common/fields/FieldLabel";
import FieldHint from "@/components/common/fields/FieldHint";

/**
 * URLs the administrator registers at an identity provider, laid out like a form field with a copy
 * button on each, read-only.
 */
export default function CopyableURL({
  id,
  title,
  description,
  urls,
}: {
  id: string;
  title: string;
  description: string;
  urls: string[];
}) {
  return (
    <div>
      <FieldLabel id={id}>{title}</FieldLabel>
      <div className="space-y-2">
        {urls.map((url) => (
          <div key={url} className="flex items-center gap-2">
            <code className="flex-1 px-3 py-2.5 bg-background border border-border rounded-lg text-sm font-mono text-text-secondary truncate">
              {url}
            </code>
            <CopyButton text={url} size="md" />
          </div>
        ))}
      </div>
      <FieldHint id={`${id}-hint`}>{description}</FieldHint>
    </div>
  );
}
