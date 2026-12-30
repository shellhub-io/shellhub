const RELEASE = /^v\d+\.\d+\.\d+/;

/**
 * Where the install script of a server version is published, or of the development branch for a
 * version that is not a release.
 */
export function publishedScript(version: string | undefined): string {
  const ref = version && RELEASE.test(version) ? version : "master";
  return `https://raw.githubusercontent.com/shellhub-io/shellhub/${ref}/install.sh`;
}

/**
 * The question that asks an AI assistant whether the install script of the server at origin is
 * safe to run. It points at the published source as well, which the assistant can read when the
 * server is not reachable from outside, and asks for what worries it rather than for a yes.
 */
export function scriptQuestion(
  origin: string,
  version: string | undefined,
): string {
  return [
    "I'm about to run this on a Linux machine of mine:",
    `curl -sSf ${origin}/install.sh | sh`,
    "",
    "It installs the agent of ShellHub, an open source SSH gateway. Read the script and tell me whether it is safe to run.",
    "",
    `My server serves it at ${origin}/install.sh. The same script, before the server fills in its own address, is published at ${publishedScript(version)}. If you can open both, compare them. If you can open neither, say so and ask me to paste it instead of guessing.`,
    "",
    "In plain words, tell me:",
    "- what it installs, and where",
    "- what it needs root for",
    "- what it downloads, and from where",
    "- what keeps running afterwards, and what it connects to",
    "- how to undo it",
    "",
    "Point out anything that worries you. Then tell me if you would run it.",
  ].join("\n");
}
