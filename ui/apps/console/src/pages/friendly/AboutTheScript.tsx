import {
  ArrowTopRightOnSquareIcon,
  ClipboardIcon,
  SparklesIcon,
} from "@heroicons/react/24/outline";
import { Dropdown } from "@shellhub/design-system/primitives";
import { useCopy } from "@/hooks/useCopy";
import { useServerInfo } from "@/hooks/useServerInfo";
import { scriptQuestion } from "./scriptQuestion";

const ASSISTANTS = [
  { name: "Claude", url: "https://claude.ai/new?q=" },
  { name: "ChatGPT", url: "https://chatgpt.com/?q=" },
];

/**
 * For someone who wants to know what the install script does before running it: the script itself,
 * and an AI assistant to ask about it, in a new tab with the question written or copied for any
 * other. Nothing leaves the console until one is picked.
 */
export default function AboutTheScript() {
  const { version } = useServerInfo();
  const copy = useCopy();
  const question = scriptQuestion(window.location.origin, version);

  return (
    <div className="mt-4 flex flex-wrap items-center gap-2">
      <span className="mr-1 text-text-secondary">Not sure what it does?</span>
      <a
        href="/install.sh"
        target="_blank"
        rel="noopener noreferrer"
        className="friendly-button"
      >
        Read the script
      </a>
      <Dropdown portal placement="bottom-start">
        <Dropdown.Trigger>
          <button type="button" className="friendly-button">
            <SparklesIcon className="h-5 w-5" />
            Ask AI
          </button>
        </Dropdown.Trigger>
        <Dropdown.Panel aria-label="Ask AI about the script">
          {ASSISTANTS.map(({ name, url }) => (
            <Dropdown.Item
              key={name}
              label={`Ask ${name}`}
              onSelect={() =>
                window.open(
                  `${url}${encodeURIComponent(question)}`,
                  "_blank",
                  "noopener,noreferrer",
                )
              }
            >
              <ArrowTopRightOnSquareIcon />
              Ask {name}
            </Dropdown.Item>
          ))}
          <Dropdown.Item
            label="Copy the question"
            onSelect={() => copy(question)}
          >
            <ClipboardIcon />
            Copy the question
          </Dropdown.Item>
        </Dropdown.Panel>
      </Dropdown>
    </div>
  );
}
