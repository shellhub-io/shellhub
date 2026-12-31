import preset from "@shellhub/design-system/tailwind.preset";

const token = (name) => `rgb(var(--c-${name}) / <alpha-value>)`;

/** @type {import('tailwindcss').Config} */
export default {
  presets: [preset],
  content: [
    "./src/**/*.{astro,js,ts,jsx,tsx}",
    "../../packages/design-system/{components,primitives}/**/*.{ts,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        primary: {
          DEFAULT: token("primary"),
          light: token("primary-light"),
        },
        accent: {
          green: token("accent-green"),
          red: token("accent-red"),
          yellow: token("accent-yellow"),
          blue: token("accent-blue"),
          cyan: token("accent-cyan"),
        },
        sun: token("sun"),
      },
      fontFamily: {
        sans: ['"Figtree Variable"', "system-ui", "sans-serif"],
        head: ["Gabarito", "system-ui", "sans-serif"],
      },
      fontSize: {
        "3xs": ["0.75rem", { lineHeight: "1rem" }],
        "2xs": ["0.8125rem", { lineHeight: "1.2rem" }],
        xs: ["0.875rem", { lineHeight: "1.3rem" }],
        sm: ["0.9375rem", { lineHeight: "1.45rem" }],
      },
      borderRadius: {
        md: "10px",
        lg: "13px",
        xl: "18px",
        "2xl": "22px",
      },
      boxShadow: {
        sheet: "var(--sheet-shadow)",
        showcase: "var(--sheet-shadow)",
      },
    },
  },
  plugins: [],
};
