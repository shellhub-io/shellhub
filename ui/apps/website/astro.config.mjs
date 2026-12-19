import react from "@astrojs/react";
import sitemap from "@astrojs/sitemap";
import babel from "@rolldown/plugin-babel";
import { reactCompilerPreset } from "@vitejs/plugin-react";
import { defineConfig } from "astro/config";
import Icons from "unplugin-icons/vite";
import { agents } from "./src/lib/agents.ts";
import { SITE } from "./src/lib/site.ts";

export default defineConfig({
  site: SITE,
  trailingSlash: "never",
  build: { format: "file" },
  server: { port: 8082, host: true, allowedHosts: true },
  devToolbar: { enabled: false },
  integrations: [
    react(),
    sitemap({
      filter: (page) => !new URL(page).pathname.endsWith("/404"),
      i18n: { defaultLocale: "en", locales: { en: "en", "pt-br": "pt-BR" } },
    }),
    agents(),
  ],
  vite: {
    plugins: [
      babel({ presets: [reactCompilerPreset()] }),
      Icons({ compiler: "jsx", jsx: "react" }),
    ],
  },
  compressHTML: true,
});
