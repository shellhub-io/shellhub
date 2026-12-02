import { useState, useRef, type ComponentType, type SVGProps } from "react";
import { useMutation } from "@tanstack/react-query";
import {
  InformationCircleIcon,
  ExclamationTriangleIcon,
  ExclamationCircleIcon,
  CheckCircleIcon,
  XCircleIcon,
  GlobeAltIcon,
  FlagIcon,
  KeyIcon,
  ArrowUpTrayIcon,
  DocumentIcon,
  XMarkIcon,
} from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import PageHeader from "@/components/common/PageHeader";
import { adminNavSectionTitle } from "@/components/layout/adminNav";
import CopyButton from "@/components/common/CopyButton";
import { useAdminLicense } from "@/hooks/useAdminLicense";
import { useInvalidateByIds } from "@/hooks/useInvalidateQueries";
import { formatExpiry } from "@/utils/date";
import {
  formatLicenseTimestamp,
  formatDeviceCount,
  formatRegions,
  getDisplayFeatures,
  validateLicenseFile,
  getLicenseAlertConfig,
} from "@/utils/license";
import { sendLicenseMutation, type GetLicenseResponse } from "@/client";
import PageLoader from "@/components/common/PageLoader";
import { Button, Card, IconButton } from "@shellhub/design-system/primitives";

type HeroIcon = ComponentType<SVGProps<SVGSVGElement>>;

const alertStyles: Record<
  "info" | "warning" | "error",
  {
    container: string;
    Icon: HeroIcon;
    text: string;
  }
> = {
  info: {
    container: "bg-accent-blue/[0.06] border-accent-blue/10",
    Icon: InformationCircleIcon,
    text: "text-accent-blue",
  },
  warning: {
    container: "bg-accent-yellow/[0.06] border-accent-yellow/10",
    Icon: ExclamationTriangleIcon,
    text: "text-accent-yellow",
  },
  error: {
    container: "bg-accent-red/[0.06] border-accent-red/10",
    Icon: ExclamationCircleIcon,
    text: "text-accent-red",
  },
};

function LicenseStatusAlert({
  license,
}: {
  license: GetLicenseResponse | null;
}) {
  const config = getLicenseAlertConfig(
    license
      ? {
          expired: license.expired,
          about_to_expire: license.about_to_expire,
          grace_period: license.grace_period,
        }
      : null,
  );

  if (!config) return null;

  const s = alertStyles[config.variant];
  const isUrgent = config.variant === "error" || config.variant === "warning";

  return (
    <div
      role={isUrgent ? "alert" : "status"}
      aria-live={isUrgent ? "assertive" : "polite"}
      className={cn(
        "flex items-center gap-3 px-4 py-3 rounded-lg border",
        s.container,
      )}
    >
      <s.Icon className={cn("w-5 h-5 shrink-0", s.text)} />
      <p className={cn("text-sm font-medium", s.text)}>{config.message}</p>
    </div>
  );
}

function DetailRow({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex items-center justify-between py-2.5">
      <span className="text-sm text-text-muted">{label}</span>
      <span className="text-sm font-medium text-text-primary">{children}</span>
    </div>
  );
}

function LicenseDetails({ license }: { license: GetLicenseResponse }) {
  const regionText = formatRegions(license.allowed_regions);
  const isGlobal = license.allowed_regions.length === 0;

  return (
    <section>
      <h2 className="text-xs font-mono font-semibold uppercase tracking-label text-text-muted mb-3">
        License Information
      </h2>
      <div className="divide-y divide-border">
        <DetailRow label="Issued at">
          {formatLicenseTimestamp(license.issued_at)}
        </DetailRow>
        <DetailRow label="Starts at">
          {formatLicenseTimestamp(license.starts_at)}
        </DetailRow>
        <DetailRow label="Expires at">
          {formatExpiry(license.expires_at)}
        </DetailRow>
        <DetailRow label="Allowed regions">
          <span className="inline-flex items-center gap-1.5">
            {isGlobal ? (
              <GlobeAltIcon className="w-4 h-4 text-text-muted" />
            ) : (
              <FlagIcon className="w-4 h-4 text-text-muted" />
            )}
            {regionText}
          </span>
        </DetailRow>
        <DetailRow label="Domains">
          <span className="flex flex-col items-end gap-0.5">
            <span>
              {license.domains?.length ? license.domains.join(", ") : "Any"}
            </span>
            {license.domain_allowed === false && (
              <span className="text-xs font-normal text-accent-red">
                Devices cannot connect under {license.request_host}
              </span>
            )}
          </span>
        </DetailRow>
      </div>
    </section>
  );
}

function LicenseOwner({
  customer,
}: {
  customer: GetLicenseResponse["customer"];
}) {
  return (
    <section>
      <h2 className="text-xs font-mono font-semibold uppercase tracking-label text-text-muted mb-3">
        License Owner
      </h2>
      <div className="divide-y divide-border">
        <DetailRow label="ID">
          <span className="inline-flex items-center gap-1.5">
            <code className="text-xs font-mono text-accent-cyan">
              {customer.id ?? "\u2014"}
            </code>
            {customer.id && <CopyButton text={customer.id} />}
          </span>
        </DetailRow>
        <DetailRow label="Name">{customer.name ?? "\u2014"}</DetailRow>
        <DetailRow label="Email">{customer.email ?? "\u2014"}</DetailRow>
        <DetailRow label="Company">{customer.company ?? "\u2014"}</DetailRow>
      </div>
    </section>
  );
}

function LicenseFeatures({
  features,
}: {
  features: GetLicenseResponse["features"];
}) {
  const display = getDisplayFeatures(features);

  return (
    <section>
      <h2 className="text-xs font-mono font-semibold uppercase tracking-label text-text-muted mb-3">
        Features
      </h2>
      <div className="divide-y divide-border">
        {display.map((feature) => (
          <DetailRow key={feature.name} label={feature.label}>
            {feature.type === "number" ? (
              <span className="inline-flex items-center px-2 py-0.5 text-xs font-mono font-semibold bg-primary/10 text-primary border border-primary/20 rounded">
                {formatDeviceCount(feature.value)}
              </span>
            ) : feature.value ? (
              <CheckCircleIcon
                className="w-5 h-5 text-accent-green"
                aria-label="Included"
              />
            ) : (
              <XCircleIcon
                className="w-5 h-5 text-accent-red"
                aria-label="Not included"
              />
            )}
          </DetailRow>
        ))}
      </div>
    </section>
  );
}

function LicenseUpload() {
  const invalidateLicense = useInvalidateByIds("getLicense");
  const upload = useMutation({
    ...sendLicenseMutation(),
    onSuccess: invalidateLicense,
  });
  const [file, setFile] = useState<File | null>(null);
  const [validationError, setValidationError] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{
    type: "success" | "error";
    message: string;
  } | null>(null);
  const [isDragging, setIsDragging] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const dragCounter = useRef(0);

  const selectFile = (selected: File | null) => {
    setFile(selected);
    setFeedback(null);
    setValidationError(selected ? validateLicenseFile(selected) : null);
  };

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files?.[0];
    if (selected) selectFile(selected);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    dragCounter.current = 0;
    setIsDragging(false);
    const dropped = e.dataTransfer.files?.[0];
    if (dropped) selectFile(dropped);
  };

  const clearFile = () => {
    setFile(null);
    setValidationError(null);
    if (fileInputRef.current) fileInputRef.current.value = "";
  };

  const handleUpload = async () => {
    if (!file || validationError) return;
    setFeedback(null);
    try {
      await upload.mutateAsync({ body: { file } });
      setFeedback({
        type: "success",
        message: "License uploaded successfully.",
      });
      clearFile();
    } catch {
      setFeedback({ type: "error", message: "Failed to upload the license." });
    }
  };

  const canUpload = file && !validationError && !upload.isPending;

  return (
    <section aria-labelledby="upload-license-heading">
      <h2
        id="upload-license-heading"
        className="text-xs font-mono font-semibold uppercase tracking-label text-text-muted mb-3"
      >
        Upload License
      </h2>
      <div className="space-y-3">
        <div>
          <div className="relative">
            <input
              id="license-file"
              ref={fileInputRef}
              type="file"
              accept=".dat"
              tabIndex={-1}
              onChange={handleFileChange}
              aria-describedby={
                validationError ? "license-file-error" : undefined
              }
              aria-invalid={!!validationError || undefined}
              className="sr-only"
            />

            <div
              role="button"
              tabIndex={0}
              aria-label="Choose a .dat file or drag and drop"
              onClick={() => fileInputRef.current?.click()}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  fileInputRef.current?.click();
                }
              }}
              onDrop={handleDrop}
              onDragEnter={(e) => {
                e.preventDefault();
                dragCounter.current++;
                setIsDragging(true);
              }}
              onDragOver={(e) => e.preventDefault()}
              onDragLeave={() => {
                if (--dragCounter.current === 0) setIsDragging(false);
              }}
              className={cn(
                "flex items-center gap-3 w-full px-3.5 py-2.5 rounded-lg border border-dashed cursor-pointer select-none transition-all duration-150",
                "focus-visible:ring-2 focus-visible:ring-primary/50 focus-visible:ring-offset-1 focus-visible:ring-offset-card focus-visible:outline-none",
                file && "pr-9",
                isDragging
                  ? "border-primary/50 bg-primary/[0.07]"
                  : file
                    ? "border-border-light bg-hover-subtle hover:bg-hover-medium"
                    : "border-border hover:border-border-light hover:bg-hover-subtle",
              )}
            >
              {file ? (
                <>
                  <DocumentIcon
                    className="w-4 h-4 text-primary shrink-0"
                    aria-hidden="true"
                  />
                  <span className="text-sm text-text-primary font-medium truncate flex-1 min-w-0">
                    {file.name}
                  </span>
                  <span className="text-2xs font-mono text-text-muted shrink-0">
                    {(file.size / 1024).toFixed(1)} KB
                  </span>
                </>
              ) : (
                <>
                  <ArrowUpTrayIcon
                    className="w-4 h-4 text-text-muted shrink-0"
                    aria-hidden="true"
                  />
                  <span className="text-sm">
                    <span className="text-text-secondary">
                      Choose a .dat file
                    </span>
                    <span className="text-text-muted hidden sm:inline">
                      {" "}
                      or drag and drop
                    </span>
                  </span>
                  <span className="ml-auto text-2xs font-mono text-text-muted/60 shrink-0">
                    under 32 KB
                  </span>
                </>
              )}
            </div>

            {file && (
              <IconButton
                size="sm"
                aria-label="Remove file"
                onClick={clearFile}
                className="absolute right-2.5 top-1/2 -translate-y-1/2"
              >
                <XMarkIcon className="w-3.5 h-3.5" aria-hidden="true" />
              </IconButton>
            )}
          </div>

          <div
            aria-live="polite"
            aria-atomic="true"
            className="min-h-[1rem] mt-1.5"
          >
            {validationError && (
              <p id="license-file-error" className="text-2xs text-accent-red">
                {validationError}
              </p>
            )}
          </div>
        </div>

        <div className="flex items-center gap-3">
          <Button
            loading={upload.isPending}
            disabled={!canUpload}
            aria-label={
              upload.isPending
                ? "Uploading license file"
                : "Upload license file"
            }
            onClick={() => void handleUpload()}
          >
            {upload.isPending ? "Uploading..." : "Upload"}
          </Button>
          {feedback && (
            <p
              role={feedback.type === "error" ? "alert" : "status"}
              className={cn(
                "text-sm font-medium",
                feedback.type === "success"
                  ? "text-accent-green"
                  : "text-accent-red",
              )}
            >
              {feedback.message}
            </p>
          )}
        </div>
      </div>
    </section>
  );
}

/**
 * The licence page: what the installed licence permits, when it expires, and the upload for a
 * new one.
 */
export default function AdminLicense() {
  const { data, isLoading, isError } = useAdminLicense();

  if (isLoading) {
    return <PageLoader label="Loading license information" padding="fill" />;
  }

  if (isError) {
    return (
      <div className="h-full flex items-center justify-center">
        <div className="text-center" role="alert">
          <ExclamationCircleIcon className="w-10 h-10 text-accent-red mx-auto mb-3" />
          <p className="text-sm font-medium text-text-primary">
            Failed to load license information
          </p>
          <p className="text-2xs text-text-muted mt-1">
            Please try again later.
          </p>
        </div>
      </div>
    );
  }

  const installedLicense = data && "grace_period" in data ? data : null;

  return (
    <div>
      <PageHeader
        icon={<KeyIcon className="w-6 h-6" />}
        overline={adminNavSectionTitle("/admin/license")}
        title="License Details"
        description="Review the current license scope and upload a new file when your subscription changes."
      />

      <div className="space-y-6 animate-fade-in">
        <LicenseStatusAlert license={installedLicense} />

        {installedLicense && (
          <Card className="p-6 space-y-6">
            <LicenseDetails license={installedLicense} />
            <hr className="border-border" />
            <LicenseOwner customer={installedLicense.customer} />
            <hr className="border-border" />
            <LicenseFeatures features={installedLicense.features} />
          </Card>
        )}

        <Card className="p-6">
          <LicenseUpload />
        </Card>
      </div>
    </div>
  );
}
