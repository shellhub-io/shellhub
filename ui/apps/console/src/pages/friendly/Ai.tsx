import {
  ArrowTopRightOnSquareIcon,
  ClipboardDocumentCheckIcon,
  HandRaisedIcon,
  PlusIcon,
  PowerIcon,
} from "@heroicons/react/24/outline";
import { SparklesIcon } from "@heroicons/react/24/solid";
import { useState } from "react";
import { Link } from "react-router-dom";
import CopyButton from "@/components/common/CopyButton";
import RestrictedAction from "@/components/common/RestrictedAction";
import { aiClientNamed } from "@/components/friendly/aiClients";
import ClientLogo from "@/components/friendly/ClientLogo";
import CommandLine from "@/components/friendly/CommandLine";
import Face from "@/components/friendly/Face";
import Section from "@/components/friendly/Section";
import { MCP_CLIENTS } from "@/pages/mcp/mcpClients";
import { useMcpConnections } from "@/pages/mcp/useMcpConnections";
import AddAgentDialog from "./AddAgentDialog";

const AGENTS_TAB = "/team?tab=ai-agents";
const PLUGIN_URL = "https://github.com/shellhub-io/claude-plugin";
const MCP_DOCS_URL = "https://docs.shellhub.io/api/mcp";

const ASKS = [
  { ask: "Which devices are offline, and since when?", needs: "See devices" },
  { ask: "Who connected to my devices today?", needs: "See devices" },
  {
    ask: "Is there a new device waiting? Accept it and call it lobby-screen.",
    needs: "Manage devices",
  },
  {
    ask: "Check the free disk space on every device tagged edge.",
    needs: "Run commands",
  },
  {
    ask: "Why is nginx down on web-01? Look at the logs and tell me.",
    needs: "Run commands",
  },
  {
    ask: "Copy the new config to the kiosks and restart the app.",
    needs: "Run commands",
  },
];

const RULES = [
  {
    icon: HandRaisedIcon,
    title: "It does what you allow",
    text: "Let it only look, or also manage devices and run commands. You pick which devices, and as which users.",
  },
  {
    icon: ClipboardDocumentCheckIcon,
    title: "You see what it did",
    text: "When it opens a session on a device, that shows up in Sessions under its own name.",
  },
  {
    icon: PowerIcon,
    title: "You can stop it",
    text: "Each agent has its own key and end date. Remove one and it stops, without touching the others.",
  },
];

function Example() {
  return (
    <figure className="grid content-center gap-3">
      <p className="ml-auto max-w-[85%] rounded-[18px] rounded-br-md bg-primary px-4 py-2.5 text-[rgb(var(--f-go-ink))]">
        Which devices are offline?
      </p>
      <div className="flex max-w-[92%] items-end gap-2">
        <span className="friendly-ai-mark size-8">
          <SparklesIcon aria-hidden="true" className="size-4" />
        </span>
        <p className="rounded-[18px] rounded-bl-md bg-surface px-4 py-2.5 text-text-primary shadow-sm">
          Two of your 14: <b>greenhouse</b>, since this morning, and{" "}
          <b>web-01</b>, for 5 minutes. Want me to see who was on web-01 last?
        </p>
      </div>
      <figcaption className="text-right text-xs text-text-muted">
        An example
      </figcaption>
    </figure>
  );
}

/**
 * The page at /ai in the friendly interface, which tells what an AI agent can do with the
 * namespace and how to connect one: things to ask, the Claude Code plugin, the other clients, what
 * keeps an agent in check, and the MCP server under it all. Picking a client opens the dialog that
 * adds an agent, already on it.
 */
export default function Ai() {
  const { connections } = useMcpConnections();
  const [adding, setAdding] = useState<string | null>(null);
  const claudeCode = MCP_CLIENTS[0].key;
  const others = MCP_CLIENTS.filter(({ key }) => key !== claudeCode);

  return (
    <div className="pb-8">
      <div className="friendly-ai-hero grid gap-8 p-6 sm:p-9 lg:grid-cols-2">
        <div>
          <div className="flex items-center gap-3">
            <Face size={64} />
            <SparklesIcon
              aria-hidden="true"
              className="size-8 text-[rgb(var(--f-ai-b))]"
            />
          </div>
          <h1 className="mt-4 text-balance text-3xl font-semibold leading-tight text-text-primary sm:text-4xl">
            Ask <span className="friendly-ai-text">AI</span> about your devices
          </h1>
          <p className="mt-2.5 text-pretty text-lg text-text-secondary">
            Connect the AI agent you already use. You ask in your own words, and
            it looks, manages and fixes things for you.
          </p>
          <div className="mt-6 flex flex-wrap items-center gap-x-5 gap-y-3">
            <RestrictedAction permission="APIKeyCreate">
              <button
                type="button"
                className="friendly-button friendly-glow"
                data-tone="go"
                onClick={() => setAdding(claudeCode)}
              >
                <PlusIcon className="h-5 w-5" strokeWidth={2} />
                Add AI agent
              </button>
            </RestrictedAction>
            {connections.length > 0 && (
              <Link to={AGENTS_TAB} className="friendly-link">
                {connections.length === 1
                  ? "See your agent"
                  : `See your ${connections.length} agents`}
              </Link>
            )}
          </div>
        </div>
        <Example />
      </div>

      <Section title="Things to ask">
        <ul className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {ASKS.map(({ ask, needs }) => (
            <li key={ask} className="friendly-tile !justify-between">
              <p className="text-pretty text-text-primary">{ask}</p>
              <div className="flex items-center justify-between gap-3">
                <span className="text-sm text-text-muted">{needs}</span>
                <CopyButton text={ask} />
              </div>
            </li>
          ))}
        </ul>
      </Section>

      <Section title="Made for Claude Code">
        <div className="friendly-tile !flex-row flex-wrap items-center !gap-x-6 !gap-y-4 !p-6">
          <ClientLogo
            client={aiClientNamed("Claude Code")}
            className="size-12 shrink-0"
          />
          <div className="min-w-0 flex-1 basis-72">
            <p className="text-lg font-semibold text-text-primary">
              The ShellHub plugin
            </p>
            <p className="mt-0.5 text-pretty text-text-secondary">
              One command connects Claude Code and teaches it how ShellHub
              works: ssh and file copies, port forwarding, Ansible, access
              policies, provisioning keys and web endpoints.
            </p>
            <a
              href={PLUGIN_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="friendly-link mt-2 inline-flex items-center gap-1.5 text-sm"
            >
              See it on GitHub
              <ArrowTopRightOnSquareIcon className="size-4" />
            </a>
          </div>
          <RestrictedAction permission="APIKeyCreate">
            <button
              type="button"
              className="friendly-button"
              data-tone="sheet"
              onClick={() => setAdding(claudeCode)}
            >
              Get the command
            </button>
          </RestrictedAction>
        </div>
      </Section>

      <Section title="Or the one you use">
        <ul className="grid grid-cols-2 gap-3 lg:grid-cols-4">
          {others.map(({ key, label }) => (
            <li key={key}>
              <RestrictedAction permission="APIKeyCreate">
                <button
                  type="button"
                  onClick={() => setAdding(key)}
                  className="friendly-tile w-full !flex-row items-center font-semibold text-text-primary hover:bg-border"
                >
                  <ClientLogo
                    client={aiClientNamed(label)}
                    className="size-6 shrink-0"
                  />
                  {label}
                </button>
              </RestrictedAction>
            </li>
          ))}
        </ul>
      </Section>

      <Section title="You stay in charge">
        <ul className="grid gap-x-8 gap-y-6 sm:grid-cols-3">
          {RULES.map(({ icon: Icon, title, text }) => (
            <li key={title}>
              <Icon aria-hidden="true" className="size-7 text-primary" />
              <p className="mt-2 font-semibold text-text-primary">{title}</p>
              <p className="mt-0.5 text-pretty text-text-secondary">{text}</p>
            </li>
          ))}
        </ul>
      </Section>

      <Section
        title="What is under it: MCP"
        action={
          <a
            href={MCP_DOCS_URL}
            target="_blank"
            rel="noopener noreferrer"
            className="friendly-link text-sm"
          >
            Read the docs
          </a>
        }
      >
        <p className="mb-3 max-w-3xl text-pretty text-text-secondary">
          MCP is the open standard AI agents use to talk to other tools.
          ShellHub has an MCP server built in, so any agent that speaks MCP can
          connect to this address with its own key.
        </p>
        <CommandLine command={`${window.location.origin}/mcp`} />
      </Section>

      {adding && (
        <AddAgentDialog client={adding} onClose={() => setAdding(null)} />
      )}
    </div>
  );
}
