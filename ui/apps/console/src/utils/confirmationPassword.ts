let remembered: { identifier: string; password: string } | null = null;

/**
 * Keeps the password a visitor just typed for identifier, in memory only, so the confirm-account
 * page that follows can send it with the emailed code. A reload or another tab holds none, and the
 * page asks for it.
 */
export function rememberConfirmationPassword(
  identifier: string,
  password: string,
) {
  remembered = { identifier, password };
}

/**
 * The password remembered for identifier, or an empty string when none is, as after a reload, in
 * another tab, or when the one remembered is for another identifier.
 */
export function confirmationPasswordFor(identifier: string) {
  return remembered?.identifier === identifier ? remembered.password : "";
}

/** Drops the remembered password. Call it once the account is confirmed. */
export function forgetConfirmationPassword() {
  remembered = null;
}
