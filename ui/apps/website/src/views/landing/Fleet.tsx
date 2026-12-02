import { ArrowRightIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { PageSection } from "@/components/PageBlocks";

const OPS = [
  {
    title: "Provisioning keys",
    body: "A reusable credential you put in the image or the provisioning script. Devices enroll on first boot, are accepted, held for review, checked against an allowlist or decided by your webhook, and arrive with their tags applied.",
  },
  {
    title: "Tags as the unit of governance",
    body: "Group by site, hardware, firmware or customer. Policies grant access by tag, so a device enrolled with a tag is covered the moment it appears.",
  },
  {
    title: "Automation on its own identity",
    body: "An API key is a principal like a person: it holds SSH identities, policies grant it devices, and every session it opens names it. Ansible against the fleet, CI into a test rig.",
  },
];

const OTHER_PLATFORMS = ["Docker", "Podman", "Snap", "WSL 2"];

/**
 * Landing section for the step after the bench: what changes when the device becomes a product
 * and a team runs the fleet, with where the agent runs as its closing part.
 */
export function Fleet() {
  return (
    <PageSection
      eyebrow="Running a fleet"
      title={
        <>
          Built for devices nobody will click on{" "}
          <span className="text-primary">one by one.</span>
        </>
      }
      lead="What separates a fleet from three boards on a shelf is that enrollment, grouping and access happen without a person in the loop."
    >
      <div className="mt-12 grid border-t border-border md:grid-cols-3">
        {OPS.map((op, i) => (
          <div
            key={op.title}
            className={cn(
              "pt-7 md:pr-8",
              i > 0 &&
                "border-border max-md:mt-7 max-md:border-t md:border-l md:pl-8",
            )}
          >
            <h3 className="text-lg font-semibold tracking-[-0.02em]">
              {op.title}
            </h3>
            <p className="mt-2 text-sm leading-relaxed text-text-secondary">
              {op.body}
            </p>
          </div>
        ))}
      </div>

      <div className="mt-16 grid gap-8 rounded-2xl border border-border bg-surface p-7 sm:p-9 lg:grid-cols-2 lg:gap-16">
        <div>
          <p
            data-markdown-skip
            className="mb-2.5 font-mono text-2xs font-semibold uppercase tracking-label text-text-muted"
          >
            Supported platforms
          </p>
          <h3 className="text-balance text-[clamp(1.5rem,2.4vw,2rem)] font-bold leading-tight tracking-[-0.03em]">
            Runs where your devices{" "}
            <span className="text-primary">already are.</span>
          </h3>
        </div>
        <div>
          <p className="text-pretty text-[16px] leading-relaxed text-text-secondary">
            The agent runs as a{" "}
            <span className="font-medium text-text-primary">container</span>{" "}
            beside your workloads, as a{" "}
            <span className="font-medium text-text-primary">
              systemd service
            </span>{" "}
            on lean hosts, or{" "}
            <span className="font-medium text-text-primary">
              inside the firmware
            </span>{" "}
            you build with Yocto or Buildroot. On x86 and ARM, down to armv6
            boards.
          </p>
          <div className="mt-5 flex flex-wrap items-center gap-x-7 gap-y-3">
            <a
              href="/product#connect"
              className="group inline-flex items-center gap-1.5 text-sm text-primary"
            >
              See supported platforms
              <ArrowRightIcon
                className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5"
                strokeWidth={2}
                aria-hidden="true"
              />
            </a>
            <span className="text-[13px] text-text-secondary">
              {OTHER_PLATFORMS.join(" · ")}
            </span>
          </div>
        </div>
      </div>
    </PageSection>
  );
}
