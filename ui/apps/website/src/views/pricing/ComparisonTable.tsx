import { Fragment } from "react";
import { CheckIcon, XMarkIcon } from "@heroicons/react/24/outline";
import { Section, SectionHeader } from "@/components";
import { Reveal } from "@shellhub/design-system/components";

type FeatureValue = boolean | string;

interface Feature {
  name: string;
  community: FeatureValue;
  cloud: FeatureValue;
  enterprise: FeatureValue;
}

interface Category {
  label: string;
  features: Feature[];
}

const categories: Category[] = [
  {
    label: "Core",
    features: [
      { name: "SSH access", community: true, cloud: true, enterprise: true },
      { name: "Web terminal", community: true, cloud: true, enterprise: true },
      {
        name: "SCP/SFTP file transfer",
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Docker container access",
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Device tagging",
        community: true,
        cloud: true,
        enterprise: true,
      },
    ],
  },
  {
    label: "Security",
    features: [
      {
        name: "Multi-factor authentication",
        community: false,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Access policies",
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Login approvals",
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Server-side session recording",
        community: false,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Web endpoints",
        community: false,
        cloud: true,
        enterprise: true,
      },
      { name: "SSO / SAML", community: false, cloud: false, enterprise: true },
    ],
  },
  {
    label: "Management",
    features: [
      {
        name: "Namespaces",
        community: "Set per user",
        cloud: "1 per subscription",
        enterprise: "No limit",
      },
      {
        name: "Role-based access control",
        community: true,
        cloud: true,
        enterprise: true,
      },
      { name: "API keys", community: true, cloud: true, enterprise: true },
      { name: "Admin panel", community: false, cloud: false, enterprise: true },
    ],
  },
  {
    label: "Deployment",
    features: [
      {
        name: "Self-hosted on your servers",
        community: true,
        cloud: false,
        enterprise: true,
      },
      {
        name: "Managed by ShellHub",
        community: false,
        cloud: true,
        enterprise: true,
      },
    ],
  },
  {
    label: "Support",
    features: [
      {
        name: "Community (GitHub)",
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: "Ticket and email support",
        community: false,
        cloud: "Best effort",
        enterprise: "Priority",
      },
      {
        name: "Chat support",
        community: false,
        cloud: false,
        enterprise: true,
      },
      {
        name: "Rollout help",
        community: false,
        cloud: false,
        enterprise: true,
      },
    ],
  },
];

function CellValue({ value }: { value: FeatureValue }) {
  if (typeof value === "string") {
    return <span className="text-xs text-text-secondary">{value}</span>;
  }
  return (
    <>
      {value ? (
        <CheckIcon
          className="w-4 h-4 text-accent-green mx-auto"
          strokeWidth={2}
          aria-hidden="true"
        />
      ) : (
        <XMarkIcon
          className="w-4 h-4 text-text-muted/40 mx-auto"
          strokeWidth={2}
          aria-hidden="true"
        />
      )}
      <span className="sr-only">{value ? "Included" : "Not included"}</span>
    </>
  );
}

/**
 * The plan comparison table. All three plans stay side by side at every width, the columns
 * narrowing on a phone, because a feature matrix that hides two of its plans is not a comparison.
 */
export function ComparisonTable() {
  return (
    <Section>
      <SectionHeader eyebrow="Compare plans" title="Feature comparison" />

      <Reveal>
        <div>
          <table className="w-full table-fixed">
            <thead>
              <tr className="border-b border-border">
                <th
                  className="text-left py-4 pr-2 text-sm font-medium text-text-secondary w-[37%] sm:w-[40%] sm:pr-4"
                  scope="col"
                >
                  <span className="sr-only">Feature</span>
                </th>
                <th className="py-4 px-1 text-center text-xs font-semibold w-[21%] sm:w-[20%] sm:px-4 sm:text-sm">
                  Community
                </th>
                <th className="py-4 px-1 text-center text-xs font-semibold w-[21%] sm:w-[20%] sm:px-4 sm:text-sm">
                  <span className="text-primary">Cloud</span>
                </th>
                <th className="py-4 px-1 text-center text-xs font-semibold w-[21%] sm:w-[20%] sm:px-4 sm:text-sm">
                  Enterprise
                </th>
              </tr>
            </thead>
            <tbody>
              {categories.map((cat) => (
                <Fragment key={cat.label}>
                  <tr>
                    <td colSpan={4} className="pt-8 pb-3">
                      <span className="text-2xs font-mono font-semibold uppercase tracking-label text-primary">
                        {cat.label}
                      </span>
                    </td>
                  </tr>
                  {cat.features.map((f) => (
                    <tr
                      key={f.name}
                      className="border-b border-border/50 hover:bg-white/[0.01] transition-colors"
                    >
                      <td className="py-3 pr-2 text-xs text-text-secondary sm:pr-4 sm:text-sm">
                        {f.name}
                      </td>
                      <td className="py-3 px-1 text-center sm:px-4">
                        <CellValue value={f.community} />
                      </td>
                      <td className="py-3 px-1 text-center sm:px-4">
                        <CellValue value={f.cloud} />
                      </td>
                      <td className="py-3 px-1 text-center sm:px-4">
                        <CellValue value={f.enterprise} />
                      </td>
                    </tr>
                  ))}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </Reveal>
    </Section>
  );
}
