---
layout: ../../layouts/Legal.astro
title: "Privacy Policy | ShellHub"
description: "What personal data ShellHub collects on its websites and in ShellHub Cloud, why, who receives it, how long it is kept and your rights under the LGPD and GDPR."
---

# ShellHub Privacy Policy

Last updated: December 14, 2026. Também disponível em [português](/pt-br/legal/privacy-policy).

This policy explains what personal data O.S. Systems Software LTDA ("ShellHub", "we", "us")
collects through the website shellhub.io, the documentation at docs.shellhub.io and the hosted
service ShellHub Cloud at cloud.shellhub.io, what we do with it, and the rights you have over it.

## 1. Who we are

O.S. Systems Software LTDA, CNPJ 08.682.040/0001-72, Av. Domingos José de Almeida, 1146, Loja 01,
Andar 02, Areal, Pelotas, RS, 96085-470, Brazil.

For anything about your personal data, write to [contact@shellhub.io](mailto:contact@shellhub.io). This address is our channel
for data subjects under the Brazilian General Data Protection Law (LGPD). As a small processing
agent under ANPD Resolution CD/ANPD No. 2/2022, we have not appointed a data protection officer
(art. 11).

## 2. When we are controller and when we are processor

- We are the **controller** of the data in this policy: data about visitors to our websites, about
  the people who contact us, and about ShellHub Cloud account holders, including billing.
- We are a **processor** of the data our customers put into ShellHub Cloud: device information,
  session metadata, session recordings, keys and the other content of a namespace. The customer
  that owns the namespace decides how that data is used, and our Data Processing Agreement
  ([shellhub.io/legal/dpa](/legal/dpa)) governs how we handle it. If you are, for example, an employee whose
  sessions a customer records, contact that customer first.

ShellHub servers that you install on your own infrastructure do not send us personal data. They
send only the usage statistics described in section 3.6, and an administrator can turn those
off.

## 3. What we collect

### 3.1 Website visitors

- **Connection data.** Our websites are served by Cloudflare, which processes your IP address,
  browser and the pages you request in order to deliver them and protect them from abuse.
- **Analytics and ad measurement, only with your consent.** The cookie banner asks for each
  purpose separately. With Analytics on, Google Tag Manager loads Google Analytics, which records
  the pages you visit, how you arrived and a pseudonymous identifier. With Ad measurement on, it
  loads the ad tags of Google Ads, LinkedIn and Reddit, which record whether a visit from one of
  our ads led to a demo request or to a click to sign up for ShellHub Cloud, and when you send the
  demo form these services receive a SHA-256 hash of your email address, never the address itself,
  so that they can match the request to an account of theirs. Google Tag Manager tells each tag
  which purposes you allowed, through Google Consent Mode. If you reject the banner or make no
  choice, none of this loads. The sign-up pages of ShellHub
  Cloud at cloud.shellhub.io, and its sign-in page when signing in with an identity provider
  creates your account, load the same tags, under the choice you made on shellhub.io or, if
  you made none, after the same banner, and tell them when an account is created. Once loaded,
  they keep running in that browser tab for the rest of the visit, including after you sign in;
  opening the console in a new visit loads none of them. You can change your choice at any
  time with the Cookie settings link at the bottom of every page of shellhub.io. Withdrawing consent does not
  affect what was collected before.
- **Record of your cookie choice.** When you choose on the banner, and each time you change your
  choice, we store a random identifier the banner gives your browser, the purposes you accepted,
  the version of the banner, the language and path of the page, and the time. The record has no IP
  address and nothing else that identifies you. We keep it to show that you gave the consent we
  act on.
- **Embedded videos.** The page with the demo videos embeds them from youtube-nocookie.com. Your
  browser connects to YouTube when that page opens, so YouTube receives your IP address.

### 3.2 People who contact us

- **Demo and sales requests.** The form at [shellhub.io/demo](/demo) collects your name, work email,
  company, website, fleet size, how you plan to run ShellHub and your message. We use it to answer
  you and to prepare the call. To prepare it, we use an AI service (Anthropic) to summarize
  publicly available information about your company.
- **Chat.** The chat on our websites and in the console stores the messages you send and, when you
  are signed in to the console, your name, email and namespace, so that we can answer you. On
  shellhub.io the chat loads only after you turn on Support chat on the cookie banner.
- **Email.** When you write to us, we keep the messages to answer you and to follow up.

### 3.3 ShellHub Cloud account holders

- **Account.** Your name, username, email address, optional recovery email, a one-way hash of your
  password, your multi-factor authentication settings, the date of your last login, and whether you
  want to receive product news by email.
- **Sign-in with Google or GitHub.** When you sign in with Google or GitHub, we receive your name
  and email address and keep the provider's identifier for your account. We accept the sign-in only
  if the provider has verified that email address. We use the identifier only to sign you in. On an
  account created through the provider, the name and email become the account's name and email, and
  each sign-in updates them to the ones the provider sends. Signing in to an existing account adds
  the identifier and leaves its name and email unchanged. We do not receive your password and do not
  access anything else in your Google or GitHub account.
- **Billing.** When you subscribe, Stripe receives your name, email and an identifier of your
  namespace, and collects your card details directly. We do not store card numbers.
- **Onboarding survey.** When you start using the console we may ask about your use case. Contact
  details in that survey are optional, and you can answer anonymously.
- **Access records.** The access records Brazilian law requires application providers to keep:
  the IP address, source port, date and time of each use of the service (Marco Civil da Internet,
  art. 15, and Decreto 8.771/2016, art. 15-A).

Account and billing data are required to provide ShellHub Cloud. Without them we cannot open an
account or a subscription. Everything else in this section is optional.

### 3.4 Data in your namespaces

As a processor for our customers (section 2), ShellHub Cloud stores:

- devices: name, MAC address, public key, operating system, agent version, IP address and an
  approximate location derived from it;
- sessions: the SSH username, source IP address, approximate location, start and end times;
- session recordings, if the namespace owner enabled recording: everything shown in the terminal
  during the session;
- public keys, API key hashes, firewall rules, members and invitations.

Approximate locations come from a GeoIP database we host ourselves. No IP address is sent to a
third party for this.

### 3.5 Email from the service

We send service email (account confirmation, password reset, invitations, billing notices) through
SendGrid. Product news is sent only if you opted in, and you can opt out at any time.

### 3.6 Usage statistics

ShellHub servers, ours and the ones you install yourself, send our collector at
telemetry.shellhub.io an event when they start and a heartbeat once a day. The events carry a
random instance ID, the edition, version, operating system and architecture, and counts such as
the number of users, namespaces, devices and sessions. ShellHub Cloud also sends counts per
namespace, under a key made by hashing the namespace identifier with a secret the collector does
not hold. The events contain no IP addresses, hostnames, domains, email addresses, usernames,
namespace or device names, session contents or commands, and the collector drops the address
each request came from before storing anything.

The full list of fields, how long they are kept and how to turn them off are in the documentation
at [docs.shellhub.io/selfhosted/telemetry](https://docs.shellhub.io/selfhosted/telemetry). On any ShellHub server you run, setting
`SHELLHUB_TELEMETRY=false` stops all of it.

## 4. Why we use it and on what legal basis

| Purpose                                                | Legal basis (LGPD art. 7; GDPR art. 6)                        |
| ------------------------------------------------------ | ------------------------------------------------------------- |
| Run ShellHub Cloud, your account and your subscription | Performance of a contract                                     |
| Answer demo requests, sales questions and support      | Steps you asked for before a contract                         |
| Research your company before a demo call               | Legitimate interest: preparing a demo that fits your case     |
| Website analytics and ad measurement                   | Consent                                                       |
| Support chat on shellhub.io                            | Consent                                                       |
| Keep a record of your cookie choice                    | Regular exercise of rights: proving the consent we act on     |
| Product news by email                                  | Consent                                                       |
| Protect the Service from abuse and attacks             | Legitimate interest: keeping the Service and its users secure |
| Improve the product with aggregate usage statistics    | Legitimate interest: deciding what to build and support       |
| Keep access records, invoices and tax records          | Legal obligation                                              |

You may object at any time to processing based on legitimate interest (section 9). We do not sell
personal data, and we do not use it for automated decisions with legal effects on you.

## 5. Who we share it with

We host most of our systems ourselves, including the support chat (Chatwoot), forms (Formbricks),
automation (n8n) and usage statistics.

These providers process personal data on our instructions:

| Provider        | What for                                                           | Where                   |
| --------------- | ------------------------------------------------------------------ | ----------------------- |
| Hetzner Online  | Servers that run ShellHub Cloud and our self-hosted tools          | United States (Ashburn) |
| Cloudflare      | Website hosting, DNS, storage of session recordings and backups    | Global network          |
| Stripe          | Payments and subscriptions                                         | United States           |
| Twilio SendGrid | Sending email                                                      | United States           |
| Anthropic       | Summarizing public information about companies that request a demo | United States           |

These services receive data when you use a feature that relies on them, under their own privacy
policies:

| Service                 | When                                           | Where                     |
| ----------------------- | ---------------------------------------------- | ------------------------- |
| Google (Analytics, Ads) | After you accept cookies on our websites       | United States             |
| LinkedIn                | After you accept cookies on our websites       | United States and Ireland |
| Reddit                  | After you accept cookies on our websites       | United States             |
| Google (YouTube)        | When you open the page with the demo videos    | United States             |
| Google Fonts            | When the console or our emails load fonts      | United States             |
| OpenFreeMap             | When you open the device map in the console    | Content delivery network  |
| Google sign-in          | When you sign in to ShellHub Cloud with Google | United States             |
| GitHub                  | When you sign in to ShellHub Cloud with GitHub | United States             |

We also disclose personal data when the law or a court order requires it, and to a successor if our
business is sold or merged.

## 6. International transfers

Our servers are in the United States, and several providers process data there. We transfer
personal data out of Brazil when it is needed to perform your contract or the steps you asked for
before it (LGPD art. 33, IX), and, where a provider offers them, under the standard contractual
clauses approved by the ANPD (Resolution CD/ANPD No. 19/2024). For data of people in the European
Union, our US providers are certified under the EU-US Data Privacy Framework or bound by the EU
standard contractual clauses. The European Union recognizes Brazil as providing adequate
protection, so transfers from the EU to us need no further safeguard.

## 7. How long we keep it

| Data                                  | Kept for                                                                                                 |
| ------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| Account data                          | While the account exists, then deleted, except the records below that the law requires us to keep        |
| Data in a namespace                   | While the namespace exists                                                                               |
| Session recordings                    | Until the namespace is deleted, and at most 365 days after the session                                   |
| Access records                        | At least 6 months, as the Marco Civil da Internet requires, then deleted                                 |
| Billing and tax records               | 5 years, as Brazilian tax law requires                                                                   |
| Demo requests and sales conversations | As long as necessary to answer you and follow up on the conversation, or until you ask us to delete them |
| Records of cookie choices             | 5 years from the choice, as proof of consent, then deleted                                               |
| Usage statistics                      | 365 days per event, then only monthly totals without the instance ID                                     |
| Backups                               | 30 days, after which each backup is deleted                                                              |

## 8. Cookies and local storage

| Name                               | Set by             | Purpose                                                                              | When                                   |
| ---------------------------------- | ------------------ | ------------------------------------------------------------------------------------ | -------------------------------------- |
| `shellhub-consent` (local storage) | shellhub.io        | Remembers your choice on the cookie banner, for up to a year                         | Always                                 |
| `shellhub-locale` (local storage)  | shellhub.io        | Remembers the language you picked                                                    | When you switch language               |
| `cookie-consent` (local storage)   | cloud.shellhub.io  | Remembers your choice on the cookie banner                                           | Always                                 |
| `_ga`, `_ga_*`                     | Google Analytics   | Website analytics                                                                    | Only with Analytics on                 |
| `_gcl_au`                          | Google Ads         | Ad measurement                                                                       | Only with Ad measurement on            |
| `li_fat_id`, `lidc`, `bcookie`     | LinkedIn           | Ad measurement                                                                       | Only with Ad measurement on            |
| `_rdt_uuid`                        | Reddit             | Ad measurement                                                                       | Only with Ad measurement on            |
| `cw_conversation`, `cw_user_*`     | Chatwoot (our own) | Keeps your chat conversation                                                         | Only with Support chat on              |
| Console session (local storage)    | cloud.shellhub.io  | Keeps you signed in                                                                  | When you sign in                       |
| `__Host-shellhub_sso_browser`      | cloud.shellhub.io  | Ties a Google or GitHub sign-in to the browser that started it, for up to 20 minutes | When you sign in with Google or GitHub |

The sign-up pages of ShellHub Cloud at cloud.shellhub.io, and its sign-in page when signing in
with an identity provider creates your account, set the same analytics and ad cookies, on
the same condition. You can also block or delete cookies in your browser settings.

## 9. Your rights

Under the LGPD (art. 18) and, where it applies to you, the GDPR, you can ask us to:

- confirm whether we process your data and give you access to it;
- correct incomplete, inaccurate or outdated data;
- anonymize, block or delete data that is unnecessary, excessive or processed unlawfully;
- restrict processing while we check a request of yours;
- give your data to you or to another provider in a portable format;
- delete data processed on the basis of your consent, and withdraw that consent; withdrawing
  does not affect processing done before;
- tell you which third parties we share it with;
- tell you whether you can refuse consent and what happens if you do: refusing analytics cookies
  or product news changes nothing else in your use of our websites or the Service.

**You may also object at any time to processing based on legitimate interest**, including the
research we do before a demo call.

You can delete your ShellHub Cloud account yourself in the console under Account settings. For
everything else, write to [contact@shellhub.io](mailto:contact@shellhub.io). We confirm receipt at once and answer within 15
days. You may also complain to the Brazilian data protection authority (ANPD, [gov.br/anpd](https://www.gov.br/anpd)) or, in
the European Union, to your local supervisory authority.

## 10. Security

We protect personal data with encryption in transit, hashed passwords and API keys, and access
limited to the staff who need it. If a breach puts your data at risk, we tell you and the
authorities as the law requires.

## 11. Children

Our websites and ShellHub Cloud are meant for professionals and are not directed at anyone
under 18. We do not knowingly collect personal data from children.

## 12. Changes to this policy

When we change this policy we update the date at the top. If a change is material, we tell
ShellHub Cloud account holders by email or in the console at least 30 days before it takes effect.

## 13. Language

This policy is published in English and Portuguese. For people in Brazil the Portuguese version
prevails, and for everyone else the English version prevails.
