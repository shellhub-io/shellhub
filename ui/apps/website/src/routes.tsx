import React from "react";
import { m } from "@/paraglide/messages";
import type { Locale } from "@/lib/locale";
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
 * Every page of the marketing site, as data: the build writes one HTML file per path and language
 * the path has a page in (see translatedPaths), with the page's title and description in that
 * language in its head, and the navigation and the tests check a link against the paths that
 * actually exist.
 */
export const routes: {
  path: string;
  title: (locale: Locale) => string;
  description: (locale: Locale) => string;
  element: React.ReactElement;
}[] = [
  {
    path: "/",
    title: (locale) => m.route_landing_title({}, { locale }),
    description: (locale) => m.route_landing_description({}, { locale }),
    element: <Landing />,
  },
  {
    path: "/getting-started",
    title: (locale) => m.route_getting_started_title({}, { locale }),
    description: (locale) =>
      m.route_getting_started_description({}, { locale }),
    element: <GettingStarted />,
  },
  {
    path: "/enterprise",
    title: (locale) => m.route_enterprise_title({}, { locale }),
    description: (locale) => m.route_enterprise_description({}, { locale }),
    element: <Enterprise />,
  },
  {
    path: "/pricing",
    title: (locale) => m.route_pricing_title({}, { locale }),
    description: (locale) => m.route_pricing_description({}, { locale }),
    element: <Pricing />,
  },
  {
    path: "/product",
    title: (locale) => m.route_product_title({}, { locale }),
    description: (locale) => m.route_product_description({}, { locale }),
    element: <Product />,
  },
  {
    path: "/use-cases",
    title: (locale) => m.route_use_cases_title({}, { locale }),
    description: (locale) => m.route_use_cases_description({}, { locale }),
    element: <SolutionsOverview />,
  },
  {
    path: "/demo",
    title: (locale) => m.route_demo_title({}, { locale }),
    description: (locale) => m.route_demo_description({}, { locale }),
    element: <Demo />,
  },
  {
    path: "/demo/watch",
    title: (locale) => m.route_watch_title({}, { locale }),
    description: (locale) =>
      m.route_watch_description({ count: chapters.length }, { locale }),
    element: <Watch />,
  },
  {
    path: "/about",
    title: (locale) => m.route_about_title({}, { locale }),
    description: (locale) => m.route_about_description({}, { locale }),
    element: <About />,
  },
  {
    path: "/help",
    title: (locale) => m.route_help_title({}, { locale }),
    description: (locale) => m.route_help_description({}, { locale }),
    element: <Help />,
  },
];
