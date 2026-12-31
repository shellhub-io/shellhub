import { describe, expect, it } from "vitest";
import { pretendDevice } from "../pretendDevice";

const HOME = "/root";

describe("pretendDevice", () => {
  it.each([
    ["for i in 1 2 3; do echo $i; done | wc -l", "3"],
    ["echo one two | awk '{print $2}'", "two"],
    ["echo hi | sed s/h/H/", "Hi"],
    ["echo '{\"a\":[1,2]}' | jq .a[1]", "2"],
    ["echo $USER at $HOSTNAME", "root at rasp"],
    ["sudo hostname", "rasp"],
    ["apt install vim", "apt: there is no internet in here"],
    ["nothing-like-this", "bash: nothing-like-this: command not found"],
  ])("answers %s", async (line, output) => {
    const { run } = pretendDevice("rasp", "Authorized use only");

    expect((await run(line, HOME)).output).toBe(output);
  });

  it("keeps files between lines, and says where a line ended", async () => {
    const { run } = pretendDevice("rasp", "");
    const { cwd } = await run("mkdir box && cd box && touch note", HOME);

    expect(cwd).toBe("/root/box");
    expect((await run("ls", cwd)).output).toBe("note");
  });

  it("gives up on a loop without end", async () => {
    const { run } = pretendDevice("rasp", "");

    expect((await run("while true; do :; done", HOME)).output).toMatch(
      /too many/,
    );
  });
});
