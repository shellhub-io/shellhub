import NodeRSA from "node-rsa";
import * as sshpk from "sshpk";
import { Buffer } from "buffer";

/**
 * What reading a private key told us. An encrypted key is valid: it parses, it simply needs a
 * passphrase before it can be used, and the form asks for one rather than rejecting the key. A
 * refused key carries keyType when it parses but the web terminal cannot sign with its type.
 */
export type KeyValidationResult =
  | { valid: true; encrypted: false }
  | { valid: true; encrypted: true }
  | { valid: false; error: string; keyType?: string };

const SIGNABLE_KEY_TYPES: ReadonlySet<string> = new Set([
  "rsa",
  "ecdsa",
  "ed25519",
]);

/**
 * Thrown for a private key whose type the web terminal cannot sign a login challenge with. Its
 * message names the type and is fit to show the user.
 */
export class UnsupportedKeyTypeError extends Error {
  /**
   * Takes the key type as sshpk names it ("dsa") and keeps it in keyType. The message shows it
   * upper-cased and lists the types the web terminal signs with.
   */
  constructor(readonly keyType: string) {
    super(
      `${keyType.toUpperCase()} keys are not supported. Use an RSA, ECDSA or Ed25519 key.`,
    );
    this.name = "UnsupportedKeyTypeError";
  }
}

function parseSignableKey(pem: string, passphrase?: string): sshpk.PrivateKey {
  const key = sshpk.parsePrivateKey(pem, "auto", { passphrase });
  if (!SIGNABLE_KEY_TYPES.has(key.type)) {
    throw new UnsupportedKeyTypeError(key.type);
  }
  return key;
}

/**
 * Parses a PEM private key to find out whether it is usable. Never throws — an encrypted key
 * reports valid and encrypted, a key of a type the web terminal cannot sign with reports
 * UnsupportedKeyTypeError's message and keyType, and anything else reports "Invalid private key
 * format.". sshpk reports an encrypted key's type only after it decrypts the key, so an encrypted
 * key of an unsupported type reports valid here and getFingerprint refuses it.
 */
export function validatePrivateKey(pem: string): KeyValidationResult {
  try {
    parseSignableKey(pem);
    return { valid: true, encrypted: false };
  } catch (err) {
    if (err instanceof UnsupportedKeyTypeError) {
      return { valid: false, error: err.message, keyType: err.keyType };
    }
    const e = err instanceof Error ? err : null;
    if (e?.name === "KeyEncryptedError") {
      return { valid: true, encrypted: true };
    }
    return { valid: false, error: "Invalid private key format." };
  }
}

/**
 * The MD5 fingerprint of a private key, in the form the server stores. Throws
 * UnsupportedKeyTypeError for a key the web terminal cannot sign with, KeyEncryptedError for an
 * encrypted key without a passphrase, and a parse error (KeyParseError in most cases) for a wrong
 * passphrase or text that is not a private key.
 */
export function getFingerprint(pem: string, passphrase?: string): string {
  const key = parseSignableKey(pem, passphrase);
  return key.fingerprint("md5").toString();
}

/**
 * The key's algorithm and strength as a display string ("RSA 4096", "ECDSA P-256"). Throws as
 * getFingerprint does.
 */
export function getAlgorithm(pem: string, passphrase?: string): string {
  const key = parseSignableKey(pem, passphrase);
  switch (key.type) {
    case "rsa":
      return `RSA ${key.size}`;
    case "ecdsa": {
      const curve = (key as { curve?: string }).curve;
      if (curve === "nistp256") return "ECDSA P-256";
      if (curve === "nistp384") return "ECDSA P-384";
      if (curve === "nistp521") return "ECDSA P-521";
      return `ECDSA ${key.size}`;
    }
    case "ed25519":
      return "Ed25519";
    default:
      throw new UnsupportedKeyTypeError(key.type);
  }
}

function rsaSigningScheme(algorithm?: string) {
  switch (algorithm) {
    case "rsa-sha2-512":
      return "pkcs1-sha512";
    case "rsa-sha2-256":
      return "pkcs1-sha256";
    default:
      return "pkcs1-sha1";
  }
}

function generateRsaKeySignature(
  privateKeyPem: string,
  challenge: Buffer,
  algorithm?: string,
): string {
  const key = new NodeRSA(privateKeyPem);
  key.setOptions({ signingScheme: rsaSigningScheme(algorithm) });
  return key.sign(challenge, "base64");
}

/**
 * Signs a login challenge with a private key. RSA is decrypted to PEM and signed through the
 * separate RSA path, because the server verifies RSA signatures in a format sshpk does not
 * produce directly. An RSA key hashes with SHA-512 or SHA-256 when algorithm is rsa-sha2-512 or
 * rsa-sha2-256, and with SHA-1 otherwise; other keys ignore algorithm. Throws as getFingerprint
 * does.
 */
export function generateSignature(
  privateKey: string,
  challenge: Buffer,
  passphrase?: string,
  algorithm?: string,
): string {
  const parsedKey = parseSignableKey(privateKey, passphrase);
  if (parsedKey.type === "rsa") {
    const decryptedPem = parsedKey.toString("pem");
    return generateRsaKeySignature(decryptedPem, challenge, algorithm);
  }

  let hashAlgo: sshpk.AlgorithmHashType = "sha512"; // ed25519 uses sha512
  if (parsedKey.type === "ecdsa") {
    const curve = (parsedKey as { curve?: string }).curve;
    if (curve === "nistp256") hashAlgo = "sha256";
    else if (curve === "nistp384") hashAlgo = "sha384";
  }

  const signer = parsedKey.createSign(hashAlgo);
  signer.update(challenge);
  const sig = signer.sign();

  if (parsedKey.type === "ecdsa") {
    const buf = sig.toBuffer("ssh");
    const algLen = buf.readUInt32BE(0);
    const blobLen = buf.readUInt32BE(4 + algLen);
    return buf.subarray(8 + algLen, 8 + algLen + blobLen).toString("base64");
  }

  return sig.toBuffer().toString("base64");
}

function ed25519Blob(raw32: Uint8Array): Uint8Array {
  const type = new TextEncoder().encode("ssh-ed25519");
  const blob = new Uint8Array(4 + type.length + 4 + raw32.length);
  const view = new DataView(blob.buffer);
  let offset = 0;
  view.setUint32(offset, type.length);
  offset += 4;
  blob.set(type, offset);
  offset += type.length;
  view.setUint32(offset, raw32.length);
  offset += 4;
  blob.set(raw32, offset);

  return blob;
}

/** Build an OpenSSH `authorized_keys` line ("ssh-ed25519 <base64>") from a raw
 * 32-byte Ed25519 public key. */
export function ed25519PublicKeyLine(raw32: Uint8Array): string {
  return `ssh-ed25519 ${Buffer.from(ed25519Blob(raw32)).toString("base64")}`;
}

/** Compute the OpenSSH SHA256 fingerprint ("SHA256:<base64 unpadded>") of a raw
 * 32-byte Ed25519 public key, matching the gateway's identity resolution. */
export async function sha256Fingerprint(raw32: Uint8Array): Promise<string> {
  const blob = ed25519Blob(raw32);
  const digest = await crypto.subtle.digest(
    "SHA-256",
    blob.buffer as ArrayBuffer,
  );

  return `SHA256:${Buffer.from(digest).toString("base64").replace(/=+$/, "")}`;
}

const SSH_KEY_PREFIXES = [
  "ssh-rsa",
  "ssh-dss",
  "ssh-ed25519",
  "ecdsa-sha2-nistp256",
  "ecdsa-sha2-nistp384",
  "ecdsa-sha2-nistp521",
];

const PEM_BEGIN = "-----BEGIN";

/**
 * Basic browser-side validation for SSH public keys.
 * Checks for OpenSSH format (ssh-rsa ...) or PEM format (-----BEGIN ...).
 */
export function isPublicKeyValid(key: string): boolean {
  const trimmed = key.trim();
  if (!trimmed) return false;

  for (const prefix of SSH_KEY_PREFIXES) {
    if (trimmed.startsWith(prefix)) {
      const parts = trimmed.split(/\s+/);
      if (parts.length >= 2 && parts[1].length > 10) return true;
    }
  }

  if (trimmed.startsWith(PEM_BEGIN)) {
    return trimmed.includes("-----END");
  }

  return false;
}
