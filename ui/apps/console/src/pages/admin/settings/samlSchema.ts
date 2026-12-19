import { z } from "zod";
import type {
  ConfigureSamlAuthenticationData,
  GetAuthenticationSettingsResponse,
} from "@/client";
import { isWebUrl } from "@/utils/webUrl";

/**
 * The stored SAML configuration, taken from the generated response type so the form and the API
 * cannot drift.
 */
export type SamlSettings =
  NonNullable<GetAuthenticationSettingsResponse>["saml"];

function isCertValid(s: string): boolean {
  return (
    s.includes("-----BEGIN CERTIFICATE-----") &&
    s.includes("-----END CERTIFICATE-----")
  );
}

function normalizeCert(raw: string): string {
  const begin = "-----BEGIN CERTIFICATE-----";
  const end = "-----END CERTIFICATE-----";
  if (!raw.includes(begin) || !raw.includes(end)) return raw;
  const body = raw
    .slice(raw.indexOf(begin) + begin.length, raw.lastIndexOf(end))
    .replace(/\s+/g, "");
  return `${begin}\n${body}\n${end}`;
}

/**
 * Validates the SAML form. The metadata URL and the manual fields are alternatives, so exactly
 * one branch is required and the other is left alone.
 */
export const samlSchema = z
  .object({
    name: z.string().max(64, "Up to 64 characters"),
    useMetadataUrl: z.boolean(),
    metadataUrl: z.string(),
    postUrl: z.string(),
    redirectUrl: z.string(),
    preferredBinding: z.enum(["", "post", "redirect"]),
    entityId: z.string(),
    certificate: z.string(),
    emailMapping: z.string(),
    nameMapping: z.string(),
    signRequests: z.boolean(),
  })
  .superRefine((values, ctx) => {
    if (values.useMetadataUrl) {
      if (!values.metadataUrl || !isWebUrl(values.metadataUrl)) {
        ctx.addIssue({
          code: "custom",
          path: ["metadataUrl"],
          message: "Must be a valid URL",
        });
      }
      return;
    }

    if (!values.postUrl && !values.redirectUrl) {
      ctx.addIssue({
        code: "custom",
        path: ["postUrl"],
        message: "At least one Sign-On URL (POST or Redirect) is required",
      });
    } else {
      if (values.postUrl && !isWebUrl(values.postUrl)) {
        ctx.addIssue({
          code: "custom",
          path: ["postUrl"],
          message: "Must be a valid URL",
        });
      }
      if (values.redirectUrl && !isWebUrl(values.redirectUrl)) {
        ctx.addIssue({
          code: "custom",
          path: ["redirectUrl"],
          message: "Must be a valid URL",
        });
      }
    }

    if (!values.entityId.trim()) {
      ctx.addIssue({
        code: "custom",
        path: ["entityId"],
        message: "Entity ID is required",
      });
    }

    if (!values.certificate.trim()) {
      ctx.addIssue({
        code: "custom",
        path: ["certificate"],
        message: "Certificate is required",
      });
    } else if (!isCertValid(values.certificate)) {
      ctx.addIssue({
        code: "custom",
        path: ["certificate"],
        message: "Must include BEGIN CERTIFICATE and END CERTIFICATE markers",
      });
    }
  });

/**
 * The SAML form's values, derived from the schema.
 */
export type SamlFormValues = z.infer<typeof samlSchema>;

/**
 * Fills the SAML form from the stored configuration, or with blanks when there is none, keeping the
 * name SAML had before it was turned off.
 */
export function buildSamlDefaults(
  existingConfig: SamlSettings | null | undefined,
): SamlFormValues {
  if (!existingConfig?.enabled) {
    return {
      name: existingConfig?.name || "SAML",
      useMetadataUrl: false,
      metadataUrl: "",
      postUrl: "",
      redirectUrl: "",
      preferredBinding: "",
      entityId: "",
      certificate: "",
      emailMapping: "",
      nameMapping: "",
      signRequests: false,
    };
  }

  return {
    name: existingConfig.name ?? "",
    useMetadataUrl: false,
    metadataUrl: "",
    postUrl: existingConfig.idp?.binding?.post ?? "",
    redirectUrl: existingConfig.idp?.binding?.redirect ?? "",
    preferredBinding: existingConfig.idp?.binding?.preferred ?? "",
    entityId: existingConfig.idp?.entity_id ?? "",
    certificate: existingConfig.idp?.certificates?.[0] ?? "",
    emailMapping: existingConfig.idp?.mappings?.email ?? "",
    nameMapping: existingConfig.idp?.mappings?.name ?? "",
    signRequests: existingConfig.sp?.sign_auth_requests ?? false,
  };
}

type PreferredBinding = NonNullable<
  ConfigureSamlAuthenticationData["body"]["idp"]["binding"]
>["preferred"];

function keptPreferredBinding(values: SamlFormValues): PreferredBinding {
  if (values.preferredBinding === "post" && values.postUrl) return "post";
  if (values.preferredBinding === "redirect" && values.redirectUrl)
    return "redirect";
  return undefined;
}

/**
 * Turns validated SAML form values into the request body, sending only the branch that was
 * filled in: the metadata URL or the manual fields, never both. The manual branch carries
 * `preferredBinding` only while that binding's URL is set; the metadata branch carries none.
 */
export function buildSamlBody(values: SamlFormValues) {
  if (values.useMetadataUrl) {
    return {
      enable: true,
      name: values.name.trim(),
      idp: { metadata_url: values.metadataUrl },
      sp: { sign_requests: values.signRequests },
    };
  }
  const preferred = keptPreferredBinding(values);
  return {
    enable: true,
    name: values.name.trim(),
    idp: {
      entity_id: values.entityId,
      binding: {
        ...(values.postUrl ? { post: values.postUrl } : {}),
        ...(values.redirectUrl ? { redirect: values.redirectUrl } : {}),
        ...(preferred ? { preferred } : {}),
      },
      certificate: normalizeCert(values.certificate),
      ...(values.emailMapping || values.nameMapping
        ? {
            mappings: {
              ...(values.emailMapping ? { email: values.emailMapping } : {}),
              ...(values.nameMapping ? { name: values.nameMapping } : {}),
            },
          }
        : {}),
    },
    sp: { sign_requests: values.signRequests },
  };
}
