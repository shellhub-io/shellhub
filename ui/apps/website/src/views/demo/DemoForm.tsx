import { CheckCircleIcon, CheckIcon } from "@heroicons/react/24/outline";
import { cn } from "@shellhub/design-system/cn";
import { Button, Checkbox } from "@shellhub/design-system/primitives";
import { useRef, useState, type SubmitEvent, type ReactNode } from "react";
import { DeviceSlider } from "@/components/DeviceSlider";
import { TextLink } from "@/components/TextLink";
import { useLocale } from "@/components/useLocale";
import { reportLead, track } from "@/lib/analytics";
import { useHydrated } from "@/lib/hydration";
import type { Locale } from "@/lib/locale";
import {
  FEATURES,
  FLEET_SIZES,
  HOSTING,
  PLATFORMS,
  SALES_EMAIL,
  USE_CASES,
  submitSalesLead,
  type SalesLead,
} from "@/lib/salesLead";
import { m } from "@/paraglide/messages";

type Status = "idle" | "sending" | "sent" | "failed";

const FIELD =
  "w-full rounded-lg border border-border bg-background px-3.5 py-2.5 text-sm text-text-primary placeholder:text-text-muted transition-all duration-200 focus:border-primary/50 focus:outline-none focus:ring-1 focus:ring-primary/20";

interface Choice {
  value: string;
  title: string;
  detail?: string;
}

type Label = (
  inputs: Record<string, never>,
  options: { locale: Locale },
) => string;

const LABEL: Record<string, Label> = {
  "Remote access to a device fleet": m.demo_use_remote,
  "Services behind a device (databases, APIs, other ports)":
    m.demo_use_services,
  "Web interfaces at a URL": m.demo_use_web,
  "AI agents working on the fleet": m.demo_use_ai,
  "Something else": m.demo_use_other,
  "Linux distribution (Debian, Ubuntu, RHEL…)": m.demo_platform_distro,
  "Custom embedded Linux": m.demo_platform_custom,
  "SSH and web terminal": m.demo_feature_ssh,
  "File transfer (SCP / SFTP)": m.demo_feature_files,
  "Port forwarding and web endpoints": m.demo_feature_ports,
  "Access policies and SSH key approval": m.demo_feature_policies,
  "SSO (SAML) and MFA": m.demo_feature_sso,
  "Session recording and audit": m.demo_feature_recording,
  "API, MCP and automation": m.demo_feature_api,
  "Provisioning devices at scale": m.demo_feature_provisioning,
  "Managed by ShellHub": m.demo_hosting_managed,
  "Self-hosted": m.demo_hosting_self,
};

const title = (value: string, locale: Locale): string =>
  LABEL[value]?.({}, { locale }) ??
  (value === "Not sure yet" ? m.demo_platform_unsure({}, { locale }) : value);

const plain = (values: readonly string[], locale: Locale): Choice[] =>
  values.map((value) => ({ value, title: title(value, locale) }));

const HOSTING_DETAIL: Record<(typeof HOSTING)[number], Label> = {
  "Managed by ShellHub": m.demo_hosting_managed_detail,
  "Self-hosted": m.demo_hosting_self_detail,
  "Not sure yet": m.demo_hosting_unsure_detail,
};

const hostingChoices = (locale: Locale): Choice[] =>
  HOSTING.map((value) => ({
    value,
    title: title(value, locale),
    detail: HOSTING_DETAIL[value]({}, { locale }),
  }));

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="block">
      <span className="mb-1.5 block text-sm font-medium text-text-secondary">
        {label}
      </span>
      {children}
    </label>
  );
}

function Legend({ children, hint }: { children: ReactNode; hint?: string }) {
  return (
    <legend className="mb-3 text-sm font-medium text-text-secondary">
      {children}
      {hint && <span className="ml-1.5 text-text-muted">{hint}</span>}
    </legend>
  );
}

const DEFAULT_FLEET = FLEET_SIZES.indexOf("100");

function FleetSlider() {
  const locale = useLocale();
  const [step, setStep] = useState(DEFAULT_FLEET);
  const size = FLEET_SIZES[step];
  return (
    <fieldset>
      <legend className="mb-3 flex w-full items-baseline justify-between gap-4 text-sm font-medium text-text-secondary">
        {m.demo_form_devices({}, { locale })}
        <span className="font-semibold text-text-primary">
          {m.demo_form_devices_value({ size }, { locale })}
        </span>
      </legend>
      <input type="hidden" name="devices" value={size} />
      <DeviceSlider
        min={0}
        max={FLEET_SIZES.length - 1}
        value={step}
        onChange={setStep}
        valueText={m.demo_form_devices_value({ size }, { locale })}
        minLabel={FLEET_SIZES[0]}
        maxLabel={FLEET_SIZES[FLEET_SIZES.length - 1]}
      />
    </fieldset>
  );
}

function Missing({ message }: { message?: string }) {
  return message ? (
    <p role="alert" className="mt-2 text-sm text-accent-red">
      {message}
    </p>
  ) : null;
}

function Chips({
  legend,
  hint,
  name,
  choices,
  error,
  onChange,
}: {
  legend: string;
  hint?: string;
  name: string;
  choices: Choice[];
  error?: string;
  onChange?: () => void;
}) {
  return (
    <fieldset onChange={onChange}>
      <Legend hint={hint}>{legend}</Legend>
      <div className="flex flex-wrap gap-2">
        {choices.map((c) => (
          <label
            key={c.value}
            className="group inline-flex cursor-pointer items-center gap-1.5 rounded-md border border-border bg-background px-3 py-1.5 text-xs font-medium text-text-secondary transition-all hover:border-border-light has-[:checked]:border-primary/30 has-[:checked]:bg-primary/[0.08] has-[:checked]:text-primary has-[:checked]:ring-1 has-[:checked]:ring-primary/10 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-primary/40"
          >
            <input
              type="checkbox"
              name={name}
              value={c.value}
              className="sr-only"
            />
            <CheckIcon
              aria-hidden="true"
              strokeWidth={2.5}
              className="hidden h-3.5 w-3.5 group-has-[:checked]:block"
            />
            {c.title}
          </label>
        ))}
      </div>
      <Missing message={error} />
    </fieldset>
  );
}

function OptionGrid({
  legend,
  hint,
  columns,
  children,
}: {
  legend: string;
  hint?: string;
  columns: 1 | 2 | 3;
  children: ReactNode;
}) {
  return (
    <fieldset>
      <Legend hint={hint}>{legend}</Legend>
      <div
        className={cn(
          "grid gap-x-6 gap-y-1",
          columns === 2 && "sm:grid-cols-2",
          columns === 3 && "sm:grid-cols-3",
        )}
      >
        {children}
      </div>
    </fieldset>
  );
}

function OptionRow({
  choice,
  control,
}: {
  choice: Choice;
  control: ReactNode;
}) {
  return (
    <label className="group -mx-2 flex cursor-pointer items-start gap-3 rounded-md px-2 py-1.5 text-sm text-text-secondary transition-colors hover:bg-hover-subtle hover:text-text-primary has-[:checked]:text-text-primary has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-primary/40">
      {control}
      <span>
        {choice.title}
        {choice.detail && (
          <span className="block text-xs text-text-muted">{choice.detail}</span>
        )}
      </span>
    </label>
  );
}

function RadioOptions({
  legend,
  name,
  choices,
  columns = 2,
}: {
  legend: string;
  name: string;
  choices: Choice[];
  columns?: 1 | 2 | 3;
}) {
  return (
    <OptionGrid legend={legend} columns={columns}>
      {choices.map((c) => (
        <OptionRow
          key={c.value}
          choice={c}
          control={
            <>
              <input
                type="radio"
                name={name}
                value={c.value}
                required
                className="sr-only"
              />
              <span
                aria-hidden="true"
                className="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full border-2 border-text-muted/40 transition-all group-has-[:checked]:border-primary"
              >
                <span className="hidden h-2 w-2 rounded-full bg-primary group-has-[:checked]:block" />
              </span>
            </>
          }
        />
      ))}
    </OptionGrid>
  );
}

function CheckboxOptions({
  legend,
  hint,
  name,
  choices,
}: {
  legend: string;
  hint?: string;
  name: string;
  choices: Choice[];
}) {
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const pick = (value: string, on: boolean) =>
    setPicked((prev) => {
      const next = new Set(prev);
      if (on) next.add(value);
      else next.delete(value);
      return next;
    });
  return (
    <OptionGrid legend={legend} hint={hint} columns={2}>
      {choices.map((c) => (
        <OptionRow
          key={c.value}
          choice={c}
          control={
            <Checkbox
              name={name}
              value={c.value}
              checked={picked.has(c.value)}
              onChange={(on) => pick(c.value, on)}
              className="mt-0.5 shrink-0"
            />
          }
        />
      ))}
    </OptionGrid>
  );
}

function leadFrom(
  form: HTMLFormElement,
  origin: Pick<SalesLead, "page" | "intent">,
): SalesLead {
  const data = new FormData(form);
  const text = (key: string) => {
    const value = data.get(key);
    return typeof value === "string" ? value.trim() : "";
  };
  const all = (key: string) =>
    data.getAll(key).filter((v): v is string => typeof v === "string");
  return {
    name: text("name"),
    email: text("email"),
    company: text("company"),
    website: text("website"),
    devices: text("devices") as SalesLead["devices"],
    useCase: text("useCase") as SalesLead["useCase"],
    platform: all("platform") as SalesLead["platform"],
    features: all("features") as SalesLead["features"],
    hosting: text("hosting") as SalesLead["hosting"],
    message: text("message"),
    ...origin,
  };
}

/**
 * DemoForm is the form on /demo. It sends what a visitor tells the team to the Formbricks sales
 * survey, with origin (the page that linked here and whether it asked for a demo or for sales),
 * once every required field is filled in, they have agreed to be written to and they have picked at
 * least one platform. Send stays disabled until the page has hydrated, so the browser never submits
 * the form on its own. Once sent, the form gives way to a confirmation; when it cannot be sent, the
 * form stays filled in and offers the sales address instead. onSent runs once submitSalesLead
 * resolves, which under the dev server happens without anything sent.
 */
export function DemoForm({
  origin,
  onSent,
}: {
  origin: Pick<SalesLead, "page" | "intent">;
  onSent?: () => void;
}) {
  const locale = useLocale();
  const [status, setStatus] = useState<Status>("idle");
  const [consent, setConsent] = useState(false);
  const [platformMissing, setPlatformMissing] = useState(false);
  const hydrated = useHydrated();
  const started = useRef(false);

  const start = () => {
    if (started.current) return;
    started.current = true;
    track({
      event: "demo_form_start",
      params: { intent: origin.intent, from: origin.page },
    });
  };

  const submit = async (e: SubmitEvent<HTMLFormElement>) => {
    e.preventDefault();
    const lead = leadFrom(e.currentTarget, origin);
    if (lead.platform.length === 0) {
      setPlatformMissing(true);
      return;
    }
    setPlatformMissing(false);
    setStatus("sending");
    try {
      await submitSalesLead(lead);
      setStatus("sent");
      void reportLead(lead);
      onSent?.();
    } catch (err) {
      console.error("demo form: the request was not sent", err);
      setStatus("failed");
    }
  };

  if (status === "sent") {
    return (
      <div
        // eslint-disable-next-line jsx-a11y/prefer-tag-over-role -- an <output> is not reliably announced as a live region, so the status role stays
        role="status"
        className="rounded-2xl border border-border bg-card px-6 py-16 text-center sm:px-8"
      >
        <CheckCircleIcon
          aria-hidden="true"
          className="mx-auto h-10 w-10 text-accent-green"
        />
        <h2 className="mt-4 text-xl font-semibold">
          {m.demo_form_sent_title({}, { locale })}
        </h2>
        <p className="mx-auto mt-2 max-w-sm text-[15px] text-text-secondary">
          {m.demo_form_sent_body({}, { locale })}
        </p>
      </div>
    );
  }

  return (
    <form
      data-markdown-skip
      onSubmit={(e) => void submit(e)}
      onInput={start}
      className="rounded-2xl border border-border bg-card"
    >
      <div className="space-y-6 p-6 sm:p-8">
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label={m.demo_form_name({}, { locale })}>
            <input
              name="name"
              required
              pattern=".*\S.*"
              maxLength={120}
              autoComplete="name"
              className={FIELD}
            />
          </Field>
          <Field label={m.demo_form_email({}, { locale })}>
            <input
              name="email"
              type="email"
              required
              maxLength={254}
              autoComplete="email"
              className={FIELD}
            />
          </Field>
        </div>
        <div className="grid gap-5 sm:grid-cols-2">
          <Field label={m.demo_form_company({}, { locale })}>
            <input
              name="company"
              required
              pattern=".*\S.*"
              maxLength={120}
              autoComplete="organization"
              className={FIELD}
            />
          </Field>
          <Field label={m.demo_form_website({}, { locale })}>
            <input
              name="website"
              maxLength={200}
              autoComplete="url"
              placeholder="acme.com"
              className={FIELD}
            />
          </Field>
        </div>
        <FleetSlider />
        <RadioOptions
          legend={m.demo_form_use_case({}, { locale })}
          name="useCase"
          choices={plain(USE_CASES, locale)}
          columns={1}
        />
        <Chips
          legend={m.demo_form_platform({}, { locale })}
          hint={m.demo_form_pick_all({}, { locale })}
          name="platform"
          choices={plain(PLATFORMS, locale)}
          error={
            platformMissing ? m.demo_form_pick_one({}, { locale }) : undefined
          }
          onChange={() => setPlatformMissing(false)}
        />
        <CheckboxOptions
          legend={m.demo_form_features({}, { locale })}
          hint={m.demo_form_optional({}, { locale })}
          name="features"
          choices={plain(FEATURES, locale)}
        />
        <RadioOptions
          legend={m.demo_form_hosting({}, { locale })}
          name="hosting"
          choices={hostingChoices(locale)}
          columns={3}
        />
        <Field label={m.demo_form_message({}, { locale })}>
          <textarea
            name="message"
            rows={3}
            maxLength={2000}
            placeholder={m.demo_form_message_placeholder({}, { locale })}
            className={FIELD}
          />
        </Field>
        <p className="text-xs leading-relaxed text-text-muted">
          {m.demo_form_privacy_before({}, { locale })}{" "}
          <TextLink href="/legal/privacy-policy">
            {m.demo_form_privacy_link({}, { locale })}
          </TextLink>
          {m.demo_form_privacy_after({}, { locale })}{" "}
          <TextLink href={`mailto:${SALES_EMAIL}`}>{SALES_EMAIL}</TextLink>
        </p>
        {status === "failed" && (
          <p role="alert" className="text-sm text-accent-red">
            {m.demo_form_failed({}, { locale })}{" "}
            <a href={`mailto:${SALES_EMAIL}`} className="underline">
              {SALES_EMAIL}
            </a>
            .
          </p>
        )}
      </div>

      <div className="flex flex-col gap-4 border-t border-border px-6 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-8">
        <label
          htmlFor="demo-consent"
          className="flex items-center gap-3 text-sm text-text-secondary"
        >
          <Checkbox
            id="demo-consent"
            name="consent"
            required
            checked={consent}
            onChange={setConsent}
          />
          <span>{m.demo_form_consent({}, { locale })}</span>
        </label>
        <Button
          type="submit"
          size="lg"
          className="shrink-0 sm:min-w-28"
          disabled={!hydrated || status === "sending"}
        >
          {status === "sending"
            ? m.demo_form_sending({}, { locale })
            : m.demo_form_send({}, { locale })}
        </Button>
      </div>
    </form>
  );
}
