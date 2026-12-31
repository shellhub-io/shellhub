import { CheckIcon, XMarkIcon } from "@heroicons/react/24/outline";
import { Reveal } from "@shellhub/design-system/components";
import { Fragment } from "react";
import { Section, SectionHeader } from "@/components";
import { useLocale } from "@/components/useLocale";
import type { Locale } from "@/lib/locale";
import { m } from "@/paraglide/messages";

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

const categoriesIn = (locale: Locale): Category[] => [
  {
    label: m.pricing_cat_core({}, { locale }),
    features: [
      {
        name: m.pricing_row_ssh({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_web({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_scp({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_docker({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_tags({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
    ],
  },
  {
    label: m.pricing_cat_security({}, { locale }),
    features: [
      {
        name: m.pricing_row_mfa({}, { locale }),
        community: false,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_policies({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_approvals({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_recording({}, { locale }),
        community: false,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_endpoints({}, { locale }),
        community: false,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_sso({}, { locale }),
        community: false,
        cloud: false,
        enterprise: true,
      },
    ],
  },
  {
    label: m.pricing_cat_management({}, { locale }),
    features: [
      {
        name: m.pricing_row_namespaces({}, { locale }),
        community: m.pricing_row_namespaces_community({}, { locale }),
        cloud: m.pricing_row_namespaces_cloud({}, { locale }),
        enterprise: m.pricing_row_namespaces_enterprise({}, { locale }),
      },
      {
        name: m.pricing_row_rbac({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_api({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_admin({}, { locale }),
        community: false,
        cloud: false,
        enterprise: true,
      },
    ],
  },
  {
    label: m.pricing_cat_deployment({}, { locale }),
    features: [
      {
        name: m.pricing_row_selfhosted({}, { locale }),
        community: true,
        cloud: false,
        enterprise: true,
      },
      {
        name: m.pricing_row_managed({}, { locale }),
        community: false,
        cloud: true,
        enterprise: true,
      },
    ],
  },
  {
    label: m.pricing_cat_support({}, { locale }),
    features: [
      {
        name: m.pricing_row_community({}, { locale }),
        community: true,
        cloud: true,
        enterprise: true,
      },
      {
        name: m.pricing_row_ticket({}, { locale }),
        community: false,
        cloud: m.pricing_row_ticket_cloud({}, { locale }),
        enterprise: m.pricing_row_ticket_enterprise({}, { locale }),
      },
      {
        name: m.pricing_row_chat({}, { locale }),
        community: false,
        cloud: m.pricing_row_chat_cloud({}, { locale }),
        enterprise: true,
      },
      {
        name: m.pricing_row_rollout({}, { locale }),
        community: false,
        cloud: false,
        enterprise: true,
      },
    ],
  },
];

function CellValue({ value }: { value: FeatureValue }) {
  const locale = useLocale();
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
      <span className="sr-only">
        {value
          ? m.pricing_compare_included({}, { locale })
          : m.pricing_compare_not_included({}, { locale })}
      </span>
    </>
  );
}

/**
 * The plan comparison table. All three plans stay side by side at every width, the columns
 * narrowing on a phone, because a feature matrix that hides two of its plans is not a comparison.
 */
export function ComparisonTable() {
  const locale = useLocale();
  return (
    <Section>
      <SectionHeader
        eyebrow={m.pricing_compare_eyebrow({}, { locale })}
        title={m.pricing_compare_title({}, { locale })}
      />

      <Reveal>
        <div className="site-sheet px-3 pb-6 pt-2 sm:px-10">
          <table className="w-full table-fixed">
            <thead>
              <tr className="border-b border-border">
                <th
                  className="text-left py-4 pr-2 text-sm font-medium text-text-secondary w-[37%] sm:w-[40%] sm:pr-4"
                  scope="col"
                >
                  <span className="sr-only">
                    {m.pricing_compare_feature({}, { locale })}
                  </span>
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
              {categoriesIn(locale).map((cat) => (
                <Fragment key={cat.label}>
                  <tr>
                    <td colSpan={4} className="pt-8 pb-3">
                      <span className="text-[15px] font-semibold text-primary">
                        {cat.label}
                      </span>
                    </td>
                  </tr>
                  {cat.features.map((f) => (
                    <tr
                      key={f.name}
                      className="border-b border-border/50 hover:bg-hover-subtle transition-colors"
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
