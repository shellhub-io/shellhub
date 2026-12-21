import { generateKeyPairSync } from "node:crypto";
import { type Locator, type Page, expect } from "@playwright/test";
import { buildShortId } from "./seed";

/**
 * The master password of every vault the e2e helpers create.
 */
export const masterPassword = "vault-master-password";

const storageOptions = {
  local: "This device only",
  server: "Sync to the ShellHub server",
};

/**
 * A new 2048-bit RSA private key in PKCS #1 PEM, encrypted with passphrase when one is given.
 */
export function buildPrivateKey({ passphrase = "" } = {}) {
  return generateKeyPairSync("rsa", {
    modulusLength: 2048,
    privateKeyEncoding: passphrase
      ? { type: "pkcs1", format: "pem", cipher: "aes-256-cbc", passphrase }
      : { type: "pkcs1", format: "pem" },
    publicKeyEncoding: { type: "spki", format: "pem" },
  }).privateKey;
}

/**
 * The button the secure vault shows before it is set up.
 */
export const uninitializedState = (page: Page) =>
  page.getByRole("button", { name: "Set Up Secure Vault" });

/**
 * Opens the secure vault setup dialog on page and returns it.
 */
export async function openSetUp(page: Page) {
  await uninitializedState(page).click();
  return page.getByRole("dialog", { name: "Set up secure vault" });
}

/**
 * Creates the vault from its setup dialog with the shared master password, storing it as storage
 * says when given. Fails unless the dialog closes.
 */
export async function createVault(
  dialog: Locator,
  storage?: keyof typeof storageOptions,
) {
  if (storage) {
    await dialog.getByText(storageOptions[storage]).check();
  }
  await dialog
    .getByLabel("Master Password", { exact: true })
    .fill(masterPassword);
  await dialog
    .getByLabel("Confirm Password", { exact: true })
    .fill(masterPassword);
  await dialog.getByRole("button", { name: "Create Vault" }).click();
  await expect(dialog).toBeHidden();
}

/**
 * Opens the setup dialog on page and creates the vault, as createVault does.
 */
export async function setUpVault(
  page: Page,
  storage?: keyof typeof storageOptions,
) {
  await createVault(await openSetUp(page), storage);
}

/**
 * The vault entry of the key named name, which opens the key for editing.
 */
export const keyEntry = (page: Page, name: string) =>
  page.getByRole("button", { name: `Edit ${name}` });

/**
 * Fills the Add private key dialog with a random name, privateKey and passphrase, and submits it.
 * Returns the name and the dialog, which stays open when the vault refuses the key. It asserts
 * nothing.
 */
export async function submitKey(
  page: Page,
  { privateKey = buildPrivateKey(), passphrase = "" } = {},
) {
  const name = `e2e-key-${buildShortId()}`;
  await page.getByRole("button", { name: "Add Private Key" }).click();
  const dialog = page.getByRole("dialog", { name: "Add private key" });
  await dialog.getByLabel("Name", { exact: true }).fill(name);
  await dialog.getByRole("button", { name: "Text", exact: true }).click();
  await dialog.getByLabel("Private Key", { exact: true }).fill(privateKey);
  if (passphrase) {
    await dialog.getByLabel("Passphrase", { exact: true }).fill(passphrase);
  }
  await dialog.getByRole("button", { name: "Add key" }).click();
  return { name, dialog };
}

/**
 * Adds a key as submitKey does and returns its name. Fails unless the key shows in the vault.
 */
export async function addKey(
  page: Page,
  options?: Parameters<typeof submitKey>[1],
) {
  const { name } = await submitKey(page, options);
  await expect(keyEntry(page, name)).toBeVisible();
  return name;
}
