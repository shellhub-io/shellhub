import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import {
  consentStorageKey,
  githubUrl,
  selfHostCommunity,
  signupUrl,
  talkToSales,
  requestDemo,
  watchDemo,
} from "@/links";
import { linkEvent, track, trackLinkClicks } from "../analytics";

describe("linkEvent", () => {
  it.each([
    [signupUrl, { event: "start_cloud_click", params: {} }],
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

  it("pushes the event once the visitor accepted cookies", () => {
    localStorage.setItem(consentStorageKey, "granted");

    track({ event: "start_cloud_click", params: {} });

    expect(window.dataLayer).toEqual([{ event: "start_cloud_click" }]);
  });

  it("pushes nothing when the visitor rejected cookies", () => {
    localStorage.setItem(consentStorageKey, "denied");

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
    localStorage.setItem(consentStorageKey, "granted");
    const stop = trackLinkClicks();
    document.body.innerHTML = `<a href="${signupUrl}"><span>Start free on Cloud</span></a>`;

    await userEvent
      .setup()
      .pointer({ keys, target: screen.getByText("Start free on Cloud") });
    stop();

    expect(window.dataLayer).toEqual([{ event: "start_cloud_click" }]);
  });

  it("ignores a right click on a tracked link", async () => {
    localStorage.setItem(consentStorageKey, "granted");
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
