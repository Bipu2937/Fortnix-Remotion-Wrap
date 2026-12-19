import type { Brand, VideoProps } from "./types";

// Fortnix look: dark navy, teal-to-violet gradient, white type.
export const fortnixBrand: Brand = {
  name: "Fortnix",
  tagline: "Software that runs your business",
  primary: "#14E0C8",
  accent: "#8B5CF6",
  background: "#0A0F24",
  text: "#F5F7FF",
  logo: "",
  fontFamily:
    "Inter, 'Segoe UI', 'Helvetica Neue', Arial, system-ui, sans-serif",
};

// Studio preview data. Rosterly is a made-up product (see examples/rosterly).
export const sampleProps: VideoProps = {
  brand: { ...fortnixBrand, name: "Rosterly", tagline: "" },
  title: "Rostering for cafes and small shops",
  subtitle: "Rosters, clock-ons and timesheets in one place",
  scenes: [
    {
      headline: "Build the roster",
      body: "Drag shifts onto your team and see the wage cost as you go.",
      bullets: ["Shift templates", "Staff availability", "Wage cost view"],
      caption: "Roster builder",
    },
    {
      headline: "Clock on from a phone",
      body: "Timesheets fill themselves in from real clock-ons.",
      caption: "Time and attendance",
    },
    {
      headline: "Approve and export",
      body: "Managers approve timesheets in one place and export them to Xero.",
      caption: "Xero export",
    },
    {
      layout: "steps",
      headline: "Pay day in three steps",
      bullets: ["Approve timesheets", "Check the wage cost", "Export to Xero"],
    },
  ],
  cta: { text: "Visit rosterly.example.com", url: "rosterly.example.com" },
  release: {
    version: "v1.4",
    date: "December 2026",
    items: [
      { type: "new", text: "Shift swap requests between staff" },
      { type: "new", text: "Roster templates you can reuse each week" },
      { type: "improved", text: "Timesheet approval is now one screen" },
      { type: "fixed", text: "Sunday shifts showed the wrong break length" },
    ],
  },
  sceneSeconds: 4,
  disclosure: "",
};

/** Fills in only what a template cannot work without. Content never comes from the sample. */
export const withDefaults = (p: Partial<VideoProps>): VideoProps => ({
  ...p,
  title: p.title ?? "",
  brand: { ...fortnixBrand, ...(p.brand ?? {}) },
  style: { ...(p.style ?? {}) },
  scenes: Array.isArray(p.scenes) ? p.scenes : [],
});
