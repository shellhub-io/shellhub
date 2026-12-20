import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { statusPage } from "@/links";
import { acceptAll } from "@/test/consent";
import Demo from "..";

function at(search: string) {
  window.history.replaceState(null, "", `/demo${search}`);
}

async function fillAndSend(
  {
    message = "",
    platforms = ["Yocto", "Docker / containers"],
    features = [] as string[],
    website = "",
  } = {},
  user = userEvent.setup(),
) {
  await user.type(screen.getByLabelText("Your name"), "Ada Lovelace");
  await user.type(screen.getByLabelText("Work email"), "ada@acme.com");
  await user.type(screen.getByLabelText("Company"), "Acme");
  if (website) {
    await user.type(screen.getByLabelText("Company website"), website);
  }
  // eslint-disable-next-line testing-library/prefer-user-event -- userEvent cannot move a range input
  fireEvent.change(screen.getByRole("slider", { name: "Devices" }), {
    target: { value: "4" },
  });
  await user.click(
    screen.getByRole("radio", { name: "Remote access to a device fleet" }),
  );
  for (const p of platforms) {
    await user.click(screen.getByRole("checkbox", { name: p }));
  }
  for (const f of features) {
    await user.click(screen.getByRole("checkbox", { name: f }));
  }
  await user.click(screen.getByRole("radio", { name: /Self-hosted/ }));
  if (message) {
    await user.type(screen.getByLabelText("Anything else?"), message);
  }
  await user.click(
    screen.getByRole("checkbox", {
      name: "I agree to be emailed about this request.",
    }),
  );
  await user.click(screen.getByRole("button", { name: "Send" }));
}

function formRequests(fetch: ReturnType<typeof vi.fn>) {
  const calls = fetch.mock.calls as unknown as [string, RequestInit][];
  return calls.filter(([url]) => !url.startsWith(statusPage.url));
}

function formRequest(fetch: ReturnType<typeof vi.fn>) {
  const [call] = formRequests(fetch);
  if (!call) throw new Error("the form sent no request");
  return call;
}

function sentData(fetch: ReturnType<typeof vi.fn>) {
  const [, init] = formRequest(fetch);
  return JSON.parse(init.body as string) as {
    surveyId: string;
    finished: boolean;
    data: Record<string, unknown>;
  };
}

function okFetch() {
  const fetch = vi.fn(() =>
    Promise.resolve(new Response(null, { status: 200 })),
  );
  vi.stubGlobal("fetch", fetch);
  return fetch;
}

async function sendFrom(search = "") {
  const fetch = okFetch();
  at(search);
  render(<Demo />);
  await fillAndSend();
  await screen.findByRole("status");
  return sentData(fetch).data;
}

afterEach(() => {
  at("");
  vi.unstubAllEnvs();
  vi.restoreAllMocks();
  localStorage.clear();
  delete window.dataLayer;
});

describe("Demo", () => {
  it.each([
    { search: "", title: "Request a demo" },
    { search: "?intent=sales&from=pricing", title: "Talk to sales" },
  ])("titles the page $title for search '$search'", ({ search, title }) => {
    at(search);
    render(<Demo />);
    expect(
      screen.getByRole("heading", { level: 1, name: title }),
    ).toBeInTheDocument();
  });

  it("reports the started and the sent request to a visitor who accepted cookies", async () => {
    acceptAll();
    window.dataLayer = [];

    await sendFrom("?intent=sales&from=pricing");

    await waitFor(() =>
      expect(window.dataLayer).toEqual([
        { event: "demo_form_start", intent: "sales", from: "pricing" },
        {
          event: "generate_lead",
          intent: "sales",
          from: "pricing",
          fleet_size: "250",
          email_sha256:
            "154e1e0a1872533ddf397a16e5a65dcfe2b88b0f2bd436c54a288bac45391a47",
        },
      ]),
    );
  });

  it("titles the browser tab for sales when the link asks for sales", () => {
    at("?intent=sales&from=pricing");
    render(<Demo />);

    expect(document.title).toBe("Talk to sales | ShellHub");
  });

  it("links to the recorded demo for a visitor who would rather watch", () => {
    render(<Demo />);

    expect(
      screen.getByRole("link", {
        name: "Not ready for a call? Watch the demo",
      }),
    ).toHaveAttribute("href", "/demo/watch?from=demo");
  });

  it("sends a visitor looking for support to the help page", () => {
    render(<Demo />);

    expect(
      screen.getByRole("link", { name: "See how to reach support" }),
    ).toHaveAttribute("href", "/help");
  });

  it("stops offering the recorded demo on leaving once the request is sent", async () => {
    await sendFrom();

    // eslint-disable-next-line testing-library/prefer-user-event -- userEvent cannot leave the document with a clientY
    fireEvent.mouseLeave(document.documentElement, { clientY: -1 });

    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("sends the request with the page and intent the link gave, and confirms it", async () => {
    const fetch = okFetch();
    at("?intent=sales&from=pricing");
    render(<Demo />);

    await fillAndSend({
      message: "  A fleet of kiosks  ",
      features: ["Session recording and audit"],
      website: "acme.com",
    });

    expect(await screen.findByRole("status")).toHaveTextContent(
      "Thanks, we got it",
    );
    const [url] = formRequest(fetch);
    expect(new URL(url).pathname).toBe(
      "/api/v1/client/cmfd2n0m9000kty01q2p8tmp9/responses",
    );
    expect(sentData(fetch)).toEqual({
      surveyId: "cmx6olu9w000q01vjgccucnuc",
      finished: true,
      data: {
        name: "Ada Lovelace",
        email: "ada@acme.com",
        company: "Acme",
        website: "acme.com",
        devices: "250",
        use_case: "Remote access to a device fleet",
        platform: ["Yocto", "Docker / containers"],
        features: ["Session recording and audit"],
        hosting: "Self-hosted",
        message: "A fleet of kiosks",
        page: "pricing",
        intent: "sales",
        consent: "accepted",
        site: window.location.origin,
      },
    });
  });

  it("records a direct visit as a demo request from no page", async () => {
    const data = await sendFrom();
    expect(data).toMatchObject({ page: "direct", intent: "demo" });
    expect(data).not.toHaveProperty("message");
    expect(data).not.toHaveProperty("features");
    expect(data).not.toHaveProperty("website");
  });

  it.each([
    {
      search: "?intent=pricing",
      page: "direct",
      intent: "demo",
      why: "an unknown intent asks for a demo",
    },
    {
      search: "?from=",
      page: "direct",
      intent: "demo",
      why: "an empty from reads as no page",
    },
    {
      search: `?from=${"x".repeat(80)}`,
      page: "x".repeat(64),
      intent: "demo",
      why: "from is cut to 64 characters",
    },
  ])("$why", async ({ search, page, intent }) => {
    expect(await sendFrom(search)).toMatchObject({ page, intent });
  });

  it("marks a request sent from a pull request's preview as a test", async () => {
    vi.stubEnv("PUBLIC_SITE_ENV", "preview");
    expect(await sendFrom()).toMatchObject({ env: "preview" });
  });

  it("leaves a request from the published site unmarked", async () => {
    expect(await sendFrom()).not.toHaveProperty("env");
  });

  it("asks for a platform and sends nothing until one is picked", async () => {
    const fetch = okFetch();
    render(<Demo />);

    await fillAndSend({ platforms: [] });

    expect(screen.getByRole("alert")).toHaveTextContent("Pick at least one.");
    expect(formRequests(fetch)).toEqual([]);
  });

  it("drops the platform alert once a platform is picked", async () => {
    const user = userEvent.setup();
    okFetch();
    render(<Demo />);
    await fillAndSend({ platforms: [] }, user);
    expect(screen.getByRole("alert")).toHaveTextContent("Pick at least one.");

    await user.click(screen.getByRole("checkbox", { name: "Yocto" }));

    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the form and offers the sales address when sending fails", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.stubGlobal(
      "fetch",
      vi.fn(() => Promise.resolve(new Response(null, { status: 503 }))),
    );
    render(<Demo />);

    await fillAndSend();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "comercial@ossystems.com.br",
    );
    expect(screen.getByLabelText("Company")).toHaveValue("Acme");
  });
});
