import React from "react";
import Landing from "./views/landing";
import GettingStarted from "./views/getting-started";
import Enterprise from "./views/enterprise";
import Pricing from "./views/pricing";
import Product from "./views/product";
import Demo from "./views/demo";
import Watch from "./views/demo/watch";
import { chapters } from "./views/demo/watch/chapters";
import SolutionsOverview from "./views/solutions/Overview";
import About from "./views/about";
import Help from "./views/help";

/**
 * Every page of the marketing site, as data: the build writes one HTML file per path, with the
 * page's title and description in its head, and the navigation and the tests check a link
 * against the paths that actually exist.
 */
export const routes: {
  path: string;
  title: string;
  description: string;
  element: React.ReactElement;
}[] = [
  {
    path: "/",
    title: "ShellHub - SSH gateway for devices you cannot reach directly",
    description:
      "ShellHub is an open source SSH gateway. An agent on each device dials out, so your team reaches devices behind NAT and firewalls with standard SSH.",
    element: <Landing />,
  },
  {
    path: "/getting-started",
    title: "Get started | ShellHub",
    description:
      "Create a ShellHub Cloud account or install the Community edition with Docker, then enrol a device with one command and connect to it over SSH.",
    element: <GettingStarted />,
  },
  {
    path: "/enterprise",
    title: "Enterprise | ShellHub",
    description:
      "ShellHub Enterprise is a dedicated instance, managed by us or run on premises, with SAML single sign-on, the instance admin panel and priority support.",
    element: <Enterprise />,
  },
  {
    path: "/pricing",
    title: "Pricing | ShellHub",
    description:
      "ShellHub Cloud is free for three devices, then priced per device each month. Enterprise is a fixed subscription. Community is free and open source.",
    element: <Pricing />,
  },
  {
    path: "/product",
    title: "Product | ShellHub",
    description:
      "Connect to devices over SSH, the web terminal and port forwarding, decide access by identity and policy, record sessions, and automate with the API and MCP.",
    element: <Product />,
  },
  {
    path: "/use-cases",
    title: "Use cases | ShellHub",
    description:
      "How teams use ShellHub to reach device fleets, services behind a device, web interfaces on a URL, AI agents on the fleet, and a homelab behind CGNAT.",
    element: <SolutionsOverview />,
  },
  {
    path: "/demo",
    title: "Request a demo | ShellHub",
    description:
      "Tell the ShellHub team about your fleet and how you want to run ShellHub, and get a call that walks through your case, or a word with sales.",
    element: <Demo />,
  },
  {
    path: "/demo/watch",
    title: "Watch the demo | ShellHub",
    description: `ShellHub in ${chapters.length} short videos: reaching devices behind NAT, SSH identities and access policies, session recording, and running a team and a fleet.`,
    element: <Watch />,
  },
  {
    path: "/about",
    title: "About | ShellHub",
    description:
      "ShellHub is made by O.S. Systems, an embedded Linux company in Pelotas, Brazil, since 2002. Open source under the Apache License 2.0 since 2020.",
    element: <About />,
  },
  {
    path: "/help",
    title: "Help | ShellHub",
    description:
      "Where to get help with ShellHub: the docs, support for Cloud and Enterprise customers, the community on GitHub, the Cloud status and vulnerability reports.",
    element: <Help />,
  },
];
