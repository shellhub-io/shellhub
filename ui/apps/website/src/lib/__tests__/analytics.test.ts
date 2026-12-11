import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  githubUrl,
  selfHostCommunity,
  signupUrl,
  talkToSales,
  requestDemo,
  watchDemo,
} from "@/links";
import type { ConsentCategory } from "@/lib/consent";
import { acceptAll, storeConsent } from "@/test/consent";
import {
  linkEvent,
  passCookieChoiceToSignUp,
  reportLead,
  track,
  trackLinkClicks,
} from "../analytics";

describe("reportLead", () => {
  const lead = {
    intent: "sales" as const,
    page: "pricing",
    devices: "250" as const,
    email: "ada@acme.com",
  };

  beforeEach(() => {
    acceptAll();
    window.dataLayer = [];
  });

  afterEach(() => {
    localStorage.clear();
    delete window.dataLayer;
    vi.restoreAllMocks();
  });

  it.each(["ada@acme.com", "  Ada@Acme.COM \n"])(
    "reports the lead with the hash of %j trimmed and lowercased",
    async (email) => {
      await reportLead({ ...lead, email });

      expect(window.dataLayer).toEqual([
        {
          event: "generate_lead",
          intent: "sales",
          from: "pricing",
          fleet_size: "250",
          email_sha256:
            "154e1e0a1872533ddf397a16e5a65dcfe2b88b0f2bd436c54a288bac45391a47",
        },
      ]);
    },
  );

  it("reports nothing, and hashes nothing, before the visitor accepted cookies", async () => {
    localStorage.clear();
    const digest = vi.spyOn(crypto.subtle, "digest");

    await reportLead(lead);

    expect(window.dataLayer).toEqual([]);
    expect(digest).not.toHaveBeenCalled();
  });

  it("reports the lead without hashing the email when marketing was not accepted", async () => {
    storeConsent(["analytics"]);
    const digest = vi.spyOn(crypto.subtle, "digest");

    await reportLead(lead);

    expect(window.dataLayer).toEqual([
      {
        event: "generate_lead",
        intent: "sales",
        from: "pricing",
        fleet_size: "250",
      },
    ]);
    expect(digest).not.toHaveBeenCalled();
  });

  it("still reports the lead, without the hash, when the browser cannot hash", async () => {
    vi.spyOn(crypto.subtle, "digest").mockRejectedValue(new Error("no subtle"));
    vi.spyOn(console, "error").mockImplementation(() => {});

    await reportLead(lead);

    expect(window.dataLayer).toEqual([
      {
        event: "generate_lead",
        intent: "sales",
        from: "pricing",
        fleet_size: "250",
      },
    ]);
  });
});

describe("linkEvent", () => {
  it.each([
    [signupUrl, { event: "start_cloud_click", params: {} }],
    [
      `${signupUrl}?consent=granted`,
      { event: "start_cloud_click", params: {} },
    ],
    [selfHostCommunity.href, { event: "self_host_click", params: {} }],
    [`${githubUrl}/stargazers`, { event: "github_click", params: {} }],
    [
      talkToSales("pricing").to,
      { event: "contact_click", params: { intent: "sales", from: "pricing" } },
    ],
    [
      requestDemo("landing").to,
      { event: "contact_click", params: { intent: "demo", from: "landing" } },
    ],
    [
      watchDemo("demo-exit"),
      { event: "watch_demo_click", params: { from: "demo-exit" } },
    ],
    [
      "/pt-br/demo?from=help&intent=sales",
      { event: "contact_click", params: { intent: "sales", from: "help" } },
    ],
    [
      "/pt-br/demo/watch?from=demo",
      { event: "watch_demo_click", params: { from: "demo" } },
    ],
  ])("names the event a link to %s sends", (href, tracked) => {
    expect(linkEvent(href)).toEqual(tracked);
  });

  it.each([
    "/pricing",
    "/legal/terms",
    "https://docs.shellhub.io/",
    "https://example.com/demo?from=pricing",
    "https://example.com/demo/watch?from=demo",
  ])("sends nothing for a link to %s", (href) => {
    expect(linkEvent(href)).toBeNull();
  });
});

describe("track", () => {
  beforeEach(() => {
    window.dataLayer = [];
  });

  afterEach(() => {
    localStorage.clear();
    delete window.dataLayer;
  });

  it.each<[ConsentCategory]>([["analytics"], ["marketing"]])(
    "pushes the event once the visitor accepted %s",
    (category) => {
      storeConsent([category]);

      track({ event: "start_cloud_click", params: {} });

      expect(window.dataLayer).toEqual([{ event: "start_cloud_click" }]);
    },
  );

  it.each<[string, ConsentCategory[]]>([
    ["rejected every purpose", []],
    ["accepted only the chat", ["chat"]],
  ])("pushes nothing when the visitor %s", (_, categories) => {
    storeConsent(categories);

    track({ event: "start_cloud_click", params: {} });

    expect(window.dataLayer).toEqual([]);
  });

  it("pushes nothing before the visitor chose", () => {
    track({ event: "start_cloud_click", params: {} });

    expect(window.dataLayer).toEqual([]);
  });
});

describe("trackLinkClicks", () => {
  beforeEach(() => {
    window.dataLayer = [];
  });

  afterEach(() => {
    localStorage.clear();
    delete window.dataLayer;
  });

  it.each([
    ["a click", "[MouseLeft]"],
    ["a middle click", "[MouseMiddle]"],
  ])("reports %s on a tracked link anywhere on the page", async (_, keys) => {
    acceptAll();
    const stop = trackLinkClicks();
    document.body.innerHTML = `<a href="${signupUrl}"><span>Start free on Cloud</span></a>`;

    await userEvent
      .setup()
      .pointer({ keys, target: screen.getByText("Start free on Cloud") });
    stop();

    expect(window.dataLayer).toEqual([{ event: "start_cloud_click" }]);
  });

  it("ignores a right click on a tracked link", async () => {
    acceptAll();
    const stop = trackLinkClicks();
    document.body.innerHTML = `<a href="${signupUrl}">Start free on Cloud</a>`;

    await userEvent.setup().pointer({
      keys: "[MouseRight]",
      target: screen.getByRole("link", { name: "Start free on Cloud" }),
    });
    stop();

    expect(window.dataLayer).toEqual([]);
  });
});

describe("passCookieChoiceToSignUp", () => {
  let stop: () => void;
  let navigatedTo: string | null;

  const seeNavigation = (e: MouseEvent) => {
    const link =
      e.target instanceof Element ? e.target.closest("a[href]") : null;
    navigatedTo = link?.getAttribute("href") ?? null;
  };

  function mountSignUpLink() {
    stop = passCookieChoiceToSignUp();
    navigatedTo = null;
    window.addEventListener("click", seeNavigation);
    window.addEventListener("auxclick", seeNavigation);
    document.body.innerHTML = `<a href="${signupUrl}">Start free on Cloud</a>`;
    const link = screen.getByRole("link", { name: "Start free on Cloud" });
    link.addEventListener("click", (e) => e.preventDefault());
    return link;
  }

  function consentNavigatedWith() {
    return navigatedTo === null
      ? null
      : new URL(navigatedTo).searchParams.get("consent");
  }

  afterEach(() => {
    stop();
    window.removeEventListener("click", seeNavigation);
    window.removeEventListener("auxclick", seeNavigation);
    localStorage.clear();
    document.body.innerHTML = "";
  });

  it.each<[ConsentCategory[], string]>([
    [["analytics", "marketing", "chat"], "granted"],
    [["analytics"], "analytics"],
    [["marketing", "chat"], "marketing"],
    [["chat"], "denied"],
    [[], "denied"],
  ])(
    "carries a choice of %j as %s on the navigation a click starts, and nowhere after it",
    async (categories, passed) => {
      storeConsent(categories);
      const link = mountSignUpLink();

      await userEvent.setup().click(link);

      expect(consentNavigatedWith()).toBe(passed);
      await vi.waitFor(() => expect(link).toHaveAttribute("href", signupUrl));
    },
  );

  it("carries no choice on a right click, so a copied address has none", async () => {
    acceptAll();
    const link = mountSignUpLink();

    await userEvent.setup().pointer({ keys: "[MouseRight]", target: link });

    expect(consentNavigatedWith()).toBeNull();
  });

  it("carries no choice before the visitor chose", async () => {
    const link = mountSignUpLink();

    await userEvent.setup().click(link);

    expect(navigatedTo).toBe(signupUrl);
    expect(consentNavigatedWith()).toBeNull();
  });
});
