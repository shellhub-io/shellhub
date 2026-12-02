import preset from "@shellhub/design-system/tailwind.preset";

/** @type {import('tailwindcss').Config} */
export default {
  presets: [preset],
  content: [
    "./src/**/*.{astro,js,ts,jsx,tsx}",
    "../../packages/design-system/{components,primitives}/**/*.{ts,tsx}",
  ],
  theme: {
    extend: {
      boxShadow: {
        showcase: "0 30px 70px -30px #000",
      },
    },
  },
  plugins: [],
};
