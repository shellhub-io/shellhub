import { FAQ } from "@/components/FAQ";

const faqs = [
  {
    q: "What counts as a device?",
    a: "Any machine running the ShellHub agent that has been accepted into your namespace. Pending and rejected devices do not count.",
  },
  {
    q: "How is Cloud billed?",
    a: "By the month, on the number of accepted devices in the namespace, with the first three free. The per-device rate falls as the fleet grows. The calculator above uses the same tiers as the invoice. Payment is by credit card.",
  },
  {
    q: "How is Enterprise billed?",
    a: "As a fixed subscription sized to your fleet, whether we run the server for you or you run it on your own infrastructure. Payment is by credit card or wire transfer.",
  },
  {
    q: "Is there a trial?",
    a: "Cloud is free for up to three devices with no time limit, so there is no separate trial. For Enterprise, ask for a trial license when you request a quote.",
  },
  {
    q: "What support comes with each plan?",
    a: "Community has the GitHub community. Cloud has best-effort support by ticket and email. Enterprise has priority support by chat and email, and the managed option includes the team that operates the server.",
  },
  {
    q: "Can I move from Cloud to Enterprise, or from Community to Cloud?",
    a: "Yes. Each device points at one server, so moving means re-enrolling the agents against the new one. Nothing else about the device changes.",
  },
  {
    q: "Does ShellHub give graphical access, like VNC?",
    a: "No. ShellHub is an SSH gateway for headless Linux: servers, gateways, embedded boards and containers. For a desktop, forward a port to the VNC server on the device.",
  },
  {
    q: "Can I turn session recording off?",
    a: "Yes. Recording is a switch on each namespace. With it off, the session history still says who connected, where and when, and only the terminal content is not kept.",
  },
  {
    q: "Is the Community edition really free?",
    a: "Yes. It is open source under the Apache 2.0 license, with no device limit. The code is on GitHub.",
  },
];

/**
 * The pricing FAQ: what counts, how each plan bills, trials, support and the edition boundary.
 */
export function PricingFAQ() {
  return <FAQ items={faqs} />;
}
