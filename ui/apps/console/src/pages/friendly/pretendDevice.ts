import { Bash, defineCommand, type CustomCommand } from "just-bash/browser";

const HOME = "/root";
const LONGEST_OUTPUT = 20_000;

const HELP = `This device is pretend and lives in your browser, so break what you like.
Try: ls, cat README.txt, neofetch, ps, for i in 1 2 3; do echo $i; done`;

const ART = [
  "      .--.      ",
  "   .-(    ).    ",
  "  (  o  o  )-.  ",
  " (    --      ) ",
  "  `----------'  ",
];

const NEEDS_A_REAL_ONE = ["vi", "vim", "nano", "top", "htop", "less", "man"];
const NEEDS_INTERNET = ["apt", "apk", "dnf", "curl", "wget", "ping", "git"];

/**
 * What a command left on the terminal, and the directory it ended in.
 */
export interface Answer {
  output: string;
  cwd: string;
}

function prints(
  name: string,
  text: (args: string[]) => string,
  exitCode = 0,
): CustomCommand {
  return defineCommand(name, (args) => {
    const line = `${text(args)}\n`;
    return Promise.resolve(
      exitCode === 0
        ? { stdout: line, stderr: "", exitCode }
        : { stdout: "", stderr: line, exitCode },
    );
  });
}

function refuses(name: string, why: string): CustomCommand {
  return prints(name, () => `${name}: ${why}`, 1);
}

function commandsOf(device: string): CustomCommand[] {
  const bootedAt = Date.now();
  const uptime = () => `${Math.floor((Date.now() - bootedAt) / 60_000)} min`;
  const facts = () => [
    `root@${device}`,
    "OS: Pretend Linux",
    "Host: your browser",
    `Uptime: ${uptime()}`,
    "Shell: just-bash",
  ];

  return [
    prints("neofetch", () =>
      ART.map((art, row) => `${art}  ${facts()[row]}`).join("\n"),
    ),
    prints("uptime", () => `up ${uptime()}, 1 user: you`),
    prints("uname", (args) =>
      args.length > 0 ? `Linux ${device} 6.18.0-pretend browser` : "Linux",
    ),
    prints("whoami", () => "root"),
    prints("hostname", () => device),
    prints(
      "ps",
      () => "  PID COMMAND\n    1 init\n   42 shellhub-agent\n  101 bash",
    ),
    prints("reboot", () => "Done. It was quick, wasn't it?"),
    refuses("shutdown", "not today"),
    refuses("ssh", "you are inside already"),
    defineCommand("sudo", (args, { exec, cwd }) =>
      args.length > 0 && exec
        ? exec(args.join(" "), { cwd })
        : Promise.resolve({
            stdout: "You are root already.\n",
            stderr: "",
            exitCode: 0,
          }),
    ),
    ...NEEDS_A_REAL_ONE.map((name) => refuses(name, "needs a real device")),
    ...NEEDS_INTERNET.map((name) =>
      refuses(name, "there is no internet in here"),
    ),
  ];
}

/**
 * Starts a pretend device: a bash with files of its own, all in this tab's memory, that reaches
 * neither the network nor any real device. run answers one line at a time, keeping the files
 * between lines while the caller keeps the directory. It never rejects: what breaks the shell
 * itself, such as a loop without end, is told as output.
 */
export function pretendDevice(device: string, message: string) {
  const shell = new Bash({
    cwd: HOME,
    env: { HOME, USER: "root", HOSTNAME: device },
    files: {
      "/etc/hostname": `${device}\n`,
      "/etc/motd": `${message}\n`,
      "/etc/os-release": 'NAME="Pretend Linux"\nID=pretend\n',
      "/var/log/syslog":
        "shellhub-agent: connected\nshellhub-agent: waiting for you\n",
      [`${HOME}/README.txt`]:
        "This is not a real device. Your real ones feel just like this,\nand open right here in the console too.\n",
    },
    customCommands: commandsOf(device),
  });

  const run = async (line: string, cwd: string): Promise<Answer> => {
    if (line === "help") return { output: HELP, cwd };
    try {
      const { stdout, stderr, env } = await shell.exec(line, { cwd });
      return {
        output: `${stdout}${stderr}`
          .slice(0, LONGEST_OUTPUT)
          .replace(/\n$/, ""),
        cwd: env.PWD || cwd,
      };
    } catch (error) {
      return {
        output: `bash: ${error instanceof Error ? error.message : "it broke"}`,
        cwd,
      };
    }
  };

  return { run };
}
