import {
  generateKeyPairSync,
  randomBytes,
  sign,
  type KeyObject,
} from "node:crypto";
import { authDevice, createDeviceAuthChallenge } from "@/client";
import { buildRequestContext } from "./api";
import type { NamespaceCredential } from "./seed";
import { buildShortId } from "./seed";

const devicePrivateKeys = new Map<string, KeyObject>();

function sshString(value: Buffer | string) {
  const bytes = typeof value === "string" ? Buffer.from(value) : value;
  const length = Buffer.alloc(4);
  length.writeUInt32BE(bytes.length);
  return Buffer.concat([length, bytes]);
}

interface SignableDeviceAuth {
  public_key: string;
  tenant_id?: string;
  provisioning_key?: string;
}

/**
 * Adds the device-auth signature to body: it asks the server for a challenge and signs it with the
 * private key that buildDeviceAuthRequest made for body.public_key. Throws when that key did not
 * come from buildDeviceAuthRequest in this process, and rejects when the server refuses the request
 * or issues no challenge.
 */
export async function signDeviceAuth<T extends SignableDeviceAuth>(body: T) {
  const privateKey = devicePrivateKeys.get(body.public_key);
  if (!privateKey) {
    throw new Error(
      "the request's public key was not made by buildDeviceAuthRequest, so nothing can sign it",
    );
  }

  const { data } = await createDeviceAuthChallenge({
    ...buildRequestContext(),
  });
  if (!data.challenge) {
    throw new Error("expected the server to issue a device auth challenge");
  }

  const statement = Buffer.concat([
    sshString("shellhub-device-auth-v1"),
    sshString(data.challenge),
    sshString(body.tenant_id ?? ""),
    sshString(body.provisioning_key ?? ""),
    sshString(body.public_key),
  ]);
  const signature = Buffer.concat([
    sshString("rsa-sha2-256"),
    sshString(sign("sha256", statement, privateKey)),
  ]);

  return {
    ...body,
    challenge: data.challenge,
    signature: signature.toString("base64"),
  };
}

/**
 * A device-auth request for a new device, with a random hostname and MAC address and a fresh RSA
 * key. The private key stays in this process, so only signDeviceAuth can sign for it.
 */
export function buildDeviceAuthRequest() {
  const { publicKey, privateKey } = generateKeyPairSync("rsa", {
    modulusLength: 2048,
  });
  const publicKeyPem = publicKey
    .export({ type: "spki", format: "pem" })
    .toString();
  devicePrivateKeys.set(publicKeyPem, privateKey);
  return {
    hostname: `e2e-device-${buildShortId()}`,
    identity: {
      mac: [0x02, ...randomBytes(5)]
        .map((byte) => byte.toString(16).padStart(2, "0"))
        .join(":"),
    },
    info: {
      id: "debian",
      pretty_name: "Debian GNU/Linux 12",
      version: "12",
      arch: "x86_64",
      platform: "native" as const,
    },
    public_key: publicKeyPem,
  };
}

/**
 * Enrolls a new device through the API, with the provisioning key when the credential has one and
 * with the tenant otherwise, and returns its uid, token and name. Fails as signDeviceAuth does, and
 * rejects when the server refuses or does not return a uid and a token.
 */
export async function enrollDevice({
  tenant,
  provisioningKey,
}: NamespaceCredential) {
  const body = await signDeviceAuth({
    ...buildDeviceAuthRequest(),
    ...(provisioningKey
      ? { provisioning_key: provisioningKey }
      : { tenant_id: tenant }),
  });
  const { data } = await authDevice({ ...buildRequestContext(), body });
  if (!data.uid || !data.token) {
    throw new Error(`expected ${body.hostname} to enroll into ${tenant}`);
  }
  return { uid: data.uid, token: data.token, name: body.hostname };
}
