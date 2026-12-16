const FINGERPRINT_SHOWN = "SHA256:".length + 8;

/**
 * The first characters of an installation's key fingerprint, enough for a person to tell apart two
 * machines that share a name.
 */
export function machineKeyPrefix(fingerprint: string): string {
  return fingerprint.slice(0, FINGERPRINT_SHOWN);
}

/**
 * The name a person knows an installation by: the name the command line sent for it, or the start
 * of its key fingerprint when it sent none.
 */
export function machineLabel(name: string, fingerprint: string): string {
  return name || machineKeyPrefix(fingerprint);
}
