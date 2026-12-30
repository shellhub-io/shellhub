import CopyButton from "@/components/common/CopyButton";

/**
 * A command to copy, as one block with its copy button.
 */
export default function CommandLine({ command }: { command: string }) {
  return (
    <div className="flex flex-wrap items-center gap-3 rounded-xl bg-card py-3 pl-4 pr-3">
      <code className="min-w-0 flex-1 basis-full break-words sm:basis-0 font-mono text-sm text-text-primary [overflow-wrap:anywhere]">
        {command}
      </code>
      <CopyButton text={command} showLabel />
    </div>
  );
}
