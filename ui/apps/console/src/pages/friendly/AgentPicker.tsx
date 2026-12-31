import { aiClientNamed } from "@/components/friendly/aiClients";
import ClientLogo from "@/components/friendly/ClientLogo";
import { MCP_CLIENTS } from "@/pages/mcp/mcpClients";

/**
 * Picks the AI client to connect, by its key in MCP_CLIENTS, or null for one that is not there.
 */
export default function AgentPicker({
  value,
  onChange,
}: {
  value: string | null;
  onChange: (key: string | null) => void;
}) {
  const choices = [
    ...MCP_CLIENTS.map(({ key, label }) => ({ key, label })),
    { key: null, label: "Another one" },
  ];

  return (
    <fieldset aria-label="AI agent" className="flex flex-wrap gap-2">
      {choices.map(({ key, label }) => (
        <button
          key={label}
          type="button"
          aria-pressed={key === value}
          onClick={() => onChange(key)}
          className="friendly-chip !justify-start !rounded-xl !px-3 !py-2"
        >
          <ClientLogo
            client={key ? aiClientNamed(label) : undefined}
            className="size-5 shrink-0"
          />
          <span className="truncate">{label}</span>
        </button>
      ))}
    </fieldset>
  );
}
