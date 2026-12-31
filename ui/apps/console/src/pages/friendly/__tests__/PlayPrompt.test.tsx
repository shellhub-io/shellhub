import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import PlayPrompt from "../PlayPrompt";

async function type(...commands: string[]) {
  const user = userEvent.setup();
  render(
    <PlayPrompt device="rasp" message="Authorized use only">
      <p>The welcome</p>
    </PlayPrompt>,
  );
  const prompt = screen.getByLabelText(/Try a command/);
  for (const command of commands) await user.type(prompt, `${command}{Enter}`);
  return { user, prompt };
}

describe("PlayPrompt", () => {
  it("answers a command from the pretend device", async () => {
    await type("hostname");

    expect(await screen.findByText("rasp")).toBeInTheDocument();
  });

  it("says what it is to whoever asks for help", async () => {
    await type("help");

    expect(
      await screen.findByText(/This device is pretend/),
    ).toBeInTheDocument();
  });

  it("keeps files and the directory from one command to the next", async () => {
    const { user, prompt } = await type("mkdir box");
    await screen.findByText(/mkdir box/);
    await user.type(prompt, "cd box{Enter}");
    expect(await screen.findByText(/:~\/box\$/)).toBeInTheDocument();
    await user.type(prompt, "pwd{Enter}");

    expect(await screen.findByText("/root/box")).toBeInTheDocument();
  });

  it("brings the last command back with the arrow up", async () => {
    const { user, prompt } = await type("whoami");
    await user.type(prompt, "{ArrowUp}");

    expect(prompt).toHaveValue("whoami");
  });

  it("clears the screen, and starts over on exit", async () => {
    const { user, prompt } = await type("clear");
    expect(screen.queryByText("The welcome")).not.toBeInTheDocument();
    await user.type(prompt, "exit{Enter}");

    expect(screen.getByText("The welcome")).toBeInTheDocument();
  });
});
