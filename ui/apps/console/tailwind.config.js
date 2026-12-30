import preset from "@shellhub/design-system/tailwind.preset";
import containerQueries from "@tailwindcss/container-queries";

const token = (name, channels) =>
  `rgb(var(--c-${name}, ${channels}) / <alpha-value>)`;

/** @type {import('tailwindcss').Config} */
export default {
  presets: [preset],
  content: [
    "./index.html",
    "./src/**/*.{js,ts,jsx,tsx}",
    "../../packages/design-system/**/*.{ts,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        primary: {
          DEFAULT: token("primary", "102 122 204"),
          50: "rgb(var(--c-primary, 102 122 204) / 0.05)",
          100: "rgb(var(--c-primary, 102 122 204) / 0.1)",
          200: "rgb(var(--c-primary, 102 122 204) / 0.2)",
          300: "rgb(var(--c-primary, 102 122 204) / 0.3)",
          400: "rgb(var(--c-primary, 102 122 204) / 0.5)",
          500: token("primary", "102 122 204"),
        },
        accent: {
          green: token("accent-green", "130 165 104"),
          red: token("accent-red", "216 115 123"),
          yellow: token("accent-yellow", "191 140 93"),
          blue: token("accent-blue", "86 162 225"),
          cyan: token("accent-cyan", "78 154 163"),
        },
      },
    },
  },
  plugins: [containerQueries],
};
