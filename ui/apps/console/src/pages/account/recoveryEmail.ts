/**
 * Whether recoveryEmail is set and is the sign-in email itself, in any letter case. An account an
 * identity provider created takes its email from the provider on every sign-in, so the two can
 * meet; the server then sends no MFA reset by email, since both codes would land in one mailbox.
 */
export function recoveryEmailIsSignInEmail(
  email: string | null,
  recoveryEmail: string | null,
): boolean {
  return (
    !!email &&
    !!recoveryEmail &&
    email.toLowerCase() === recoveryEmail.toLowerCase()
  );
}
