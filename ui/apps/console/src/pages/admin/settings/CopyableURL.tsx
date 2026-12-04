import CopyButton from "@/components/common/CopyButton";
import FieldLabel from "@/components/common/fields/FieldLabel";
import FieldHint from "@/components/common/fields/FieldHint";

/**
 * A URL the administrator registers at an identity provider, laid out like a form field with a
 * copy button, read-only.
 */
export default function CopyableURL({
  id,
  title,
  description,
  url,
}: {
  id: string;
  title: string;
  description: string;
  url: string;
}) {
  return (
    <div>
      <FieldLabel id={id}>{title}</FieldLabel>
      <div className="flex items-center gap-2">
        <code className="flex-1 px-3 py-2.5 bg-background border border-border rounded-lg text-sm font-mono text-text-secondary truncate">
          {url}
        </code>
        <CopyButton text={url} size="md" />
      </div>
      <FieldHint id={`${id}-hint`}>{description}</FieldHint>
    </div>
  );
}
