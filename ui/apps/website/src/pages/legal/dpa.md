---
layout: ../../layouts/Legal.astro
title: "Data Processing Agreement | ShellHub"
description: "How ShellHub processes personal data on behalf of ShellHub Cloud customers: instructions, security, subprocessors, breaches, transfers and deletion."
---

# ShellHub Data Processing Agreement

Last updated: December 9, 2026. Também disponível em [português](/pt-br/legal/dpa).

This Data Processing Agreement ("DPA") forms part of the ShellHub Terms of Service (the
"Agreement"), between the customer that accepts it ("Customer") and O.S. Systems Software LTDA, CNPJ 08.682.040/0001-72, Av. Domingos José de
Almeida, 1146, Loja 01, Andar 02, Areal, Pelotas, RS, 96085-470, Brazil ("ShellHub").

It applies when ShellHub processes personal data on the Customer's behalf while providing ShellHub
Cloud (the "Service"), under the Brazilian General Data Protection
Law (Lei 13.709/2018, "LGPD") and, where it applies, the EU General Data Protection Regulation
(Regulation 2016/679, "GDPR") or the UK GDPR (together, "Data Protection Law"). Where this DPA and
the Agreement differ on the processing of personal data, this DPA prevails.

## 1. Roles

- The Customer is the controller (controlador) of the personal data it puts into the Service
  ("Customer Personal Data"). ShellHub is its processor (operador).
- The details of the processing are in Annex 1.
- ShellHub is the controller of the data it processes to run its own business, such as account,
  billing and support data. Its Privacy Policy covers that data, and this DPA does not.

## 2. Instructions

- ShellHub processes Customer Personal Data only on the Customer's documented instructions. The
  Agreement, this DPA and the Customer's configuration of the Service are those instructions.
  The Customer may give further written instructions consistent with the Agreement.
- ShellHub tells the Customer if it believes an instruction breaks Data Protection Law, and may
  suspend that processing until the instruction is confirmed or changed.
- ShellHub may process Customer Personal Data otherwise only where the law requires it. It tells
  the Customer before doing so, unless the law forbids that.

## 3. Customer's responsibilities

The Customer is responsible for the lawfulness of the Customer Personal Data and of its
instructions. That includes having a legal basis for recording sessions and telling the people
whose sessions are recorded or whose devices are managed.

## 4. Confidentiality

ShellHub gives access to Customer Personal Data only to staff who need it to run, secure and support
the Service, and they are bound by confidentiality.

## 5. Security

ShellHub keeps the technical and organizational measures in Annex 2 and may update them, provided
the protection does not decrease.

## 6. Subprocessors

- The Customer authorizes ShellHub to use the subprocessors listed in Annex 3.
- ShellHub announces a new subprocessor at least 30 days before it starts processing Customer
  Personal Data, by updating Annex 3 at [shellhub.io/legal/dpa](/legal/dpa) and by email to the Customer's
  account owners. The Customer may object on reasonable data protection grounds within that
  period. If the parties cannot resolve the objection, the Customer may terminate the affected
  Service and receive a refund of the fees paid for the period after termination.
- ShellHub binds each subprocessor to data protection obligations no less protective than this DPA
  and remains responsible to the Customer for the subprocessor's performance.

## 7. Requests from data subjects

ShellHub forwards to the Customer, without undue delay, any request it receives from a data subject
about Customer Personal Data, and does not answer it itself unless the Customer asks. The console
and the API let the Customer find, export, correct and delete Customer Personal Data. Where that is
not enough, ShellHub helps the Customer answer the request.

## 8. Personal data breaches

ShellHub notifies the Customer without undue delay, and within 72 hours, after becoming aware of a
personal data breach affecting Customer Personal Data. The notice describes, as far as known, what
happened, the data and data subjects concerned, the likely consequences and the measures taken. It
is completed as more becomes known. ShellHub helps the Customer meet its own duty to notify the
authorities and the data subjects (LGPD art. 48; GDPR arts. 33 and 34).

## 9. Assistance

Taking into account the nature of the processing and the information available to it, ShellHub
helps the Customer with data protection impact assessments (relatórios de impacto) and with
consultations of the authorities that concern the Service.

## 10. International transfers

- ShellHub runs the Service on servers in the United States (Annex 3), so Customer Personal Data
  is transferred out of Brazil and, for customers in the European Union, out of the EU.
- Transfers out of Brazil rely on LGPD art. 33. On the Customer's request, ShellHub signs the
  standard contractual clauses approved by the ANPD (Resolution CD/ANPD No. 19/2024, Annex II)
  without changes.
- Transfers from the European Union to ShellHub need no further safeguard, because the European
  Commission has recognized Brazil as providing adequate protection. Onward transfers to
  subprocessors in the United States rely on the provider's certification under the EU-US Data
  Privacy Framework or on the EU standard contractual clauses.

## 11. Deletion at the end of the Service

The Customer can export its data through the API at any time before it closes a namespace or an
account. When a namespace or account is deleted, or the Agreement ends, ShellHub deletes the
Customer Personal Data from the active systems at once. Copies in backups expire within 30 days.
ShellHub keeps data longer only where the law requires it.

## 12. Information and audits

ShellHub makes available the information needed to show that it meets this DPA and answers the
Customer's reasonable written questions about it. Where that information is not enough, the
Customer may audit ShellHub's compliance once a year, with 30 days' notice, at its own cost,
through an auditor bound by confidentiality, without access to other customers' data and without
disrupting the Service.

## 13. Liability and term

Each party's liability under this DPA follows the limitations in the Agreement, except where Data
Protection Law does not allow a limitation. This DPA lasts as long as ShellHub processes Customer
Personal Data.

## Annex 1. Details of the processing

| Item                        | Details                                                                                                                                                                                                                                                                                                                               |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Subject matter              | Providing the Service under the Agreement                                                                                                                                                                                                                                                                                             |
| Duration                    | For the term of the Agreement and until deletion under section 11                                                                                                                                                                                                                                                                     |
| Nature and purpose          | Hosting, storing, transmitting and displaying the data needed to connect to the Customer's devices over SSH and the web, control access to them, and record and replay sessions when the Customer enables recording                                                                                                                   |
| Data subjects               | The Customer's members and invited users; people who connect through the Service or whose activity appears in a recorded session; people whose personal data the Customer stores in device names, tags or other fields                                                                                                                |
| Categories of personal data | Names, usernames and email addresses of members and invited users; SSH usernames; IP addresses and approximate locations of devices and of connecting clients; session start and end times; device names, MAC addresses and operating system details; public keys; session recordings, which contain whatever appears in the terminal |
| Sensitive data              | Not required by the Service. A session recording may contain sensitive data if it appears in the terminal; the Customer decides whether to record                                                                                                                                                                                     |

## Annex 2. Security measures

- Encryption in transit: TLS for the web console and the API, and SSH for device and session
  traffic.
- Passwords are stored as one-way hashes, and API keys are stored as digests.
- Multi-factor authentication available to every user, and access to namespaces controlled by
  roles the Customer assigns.
- Session recordings stored in object storage that the provider encrypts at rest, and deleted at
  the latest 365 days after recording, or earlier when the namespace is deleted.
- Database and cluster backups kept for 30 days.
- Production access limited to the ShellHub staff who operate the Service.
- Infrastructure run by ShellHub in a provider data center, with the Service updated as security
  fixes are released.

## Annex 3. Subprocessors

| Subprocessor           | Processing                                                       | Location                          |
| ---------------------- | ---------------------------------------------------------------- | --------------------------------- |
| Hetzner Online GmbH    | Servers that run the Service and its database                    | United States (Ashburn, Virginia) |
| Cloudflare, Inc.       | Storage of session recordings and backups; DNS for web endpoints | United States and global network  |
| Twilio Inc. (SendGrid) | Sending service email, such as invitations to members            | United States                     |
