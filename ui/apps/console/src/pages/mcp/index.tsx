import { useState } from "react";
import { SparklesIcon, PlusIcon } from "@heroicons/react/24/outline";
import { Button } from "@shellhub/design-system/primitives";
import PageHeader from "@/components/common/PageHeader";
import RestrictedAction from "@/components/common/RestrictedAction";
import McpConnectionsList from "./McpConnectionsList";
import RegisterMcpDrawer from "./RegisterMcpDrawer";

/**
 * The MCP page: the endpoint an AI client points at, and the connections that may use it.
 */
export default function Mcp() {
  const [registerOpen, setRegisterOpen] = useState(false);

  return (
    <div>
      <PageHeader
        icon={<SparklesIcon className="w-6 h-6" />}
        overline="Model Context Protocol"
        title="MCP"
        description="Connect AI clients to ShellHub. Each connection has its own key, and its access policies decide where it runs commands."
      >
        <RestrictedAction permission="APIKeyCreate">
          <Button
            onClick={() => setRegisterOpen(true)}
            icon={<PlusIcon className="w-4 h-4" strokeWidth={2} />}
          >
            Register connection
          </Button>
        </RestrictedAction>
      </PageHeader>

      <McpConnectionsList onRegister={() => setRegisterOpen(true)} />

      <RegisterMcpDrawer
        open={registerOpen}
        onClose={() => setRegisterOpen(false)}
      />
    </div>
  );
}
