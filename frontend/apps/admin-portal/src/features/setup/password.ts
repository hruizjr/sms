import { characterCount } from '../../lib/text';

/*
 * Password rules of the admin application (G8-27): at least 12 characters and at most 128 bytes in
 * UTF-8. The server checks them again and is the authority.
 */

export const MIN_PASSWORD_CHARACTERS = 12;
export const MAX_PASSWORD_BYTES = 128;

const encoder = new TextEncoder();

/** An error message for a new password, or undefined when it is acceptable. */
export function validateNewPassword(password: string): string | undefined {
  if (password === '') return 'Enter a new password.';
  if (characterCount(password) < MIN_PASSWORD_CHARACTERS) {
    return `Use at least ${String(MIN_PASSWORD_CHARACTERS)} characters.`;
  }
  if (encoder.encode(password).length > MAX_PASSWORD_BYTES) {
    return `Use at most ${String(MAX_PASSWORD_BYTES)} bytes (fewer characters if you use accents or symbols).`;
  }
  return undefined;
}

/** An error message when the confirmation does not repeat the password. */
export function validateConfirmation(password: string, confirmation: string): string | undefined {
  if (confirmation === '') return 'Enter the new password again.';
  return confirmation === password ? undefined : 'The passwords do not match.';
}
