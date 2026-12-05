import { Buffer } from "buffer";
import * as sshpk from "sshpk";

/**
 * Whether signature signs data under the public half of the private key in pem, checked with
 * WebCrypto. algorithm names the scheme and hash for both the key import and the check. Throws
 * when pem does not parse, or when it is encrypted and passphrase is wrong.
 */
export async function verifies(
  pem: string,
  algorithm: RsaHashedImportParams | EcKeyImportParams | Algorithm,
  signature: Uint8Array,
  data: Uint8Array,
  passphrase?: string,
): Promise<boolean> {
  const spkiPem = sshpk
    .parsePrivateKey(pem, "auto", { passphrase })
    .toPublic()
    .toString("pkcs8");
  const spki = Buffer.from(
    spkiPem.replace(/-----[^-]+-----|\s/g, ""),
    "base64",
  );
  const publicKey = await crypto.subtle.importKey(
    "spki",
    new Uint8Array(spki),
    algorithm,
    false,
    ["verify"],
  );
  return crypto.subtle.verify(
    algorithm,
    publicKey,
    new Uint8Array(signature),
    new Uint8Array(data),
  );
}
