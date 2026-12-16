import { ApiError, NetworkError } from './api/client';
import { waitText } from './format';

/*
 * What an administrator is told when a request fails. Problem types come from the admin contract
 * (contracts/openapi/admin-api-v1.yaml); internal error text is never shown (AGENTS.md §8.7).
 */

const MESSAGES: Record<string, string> = {
  forbidden: 'Your role does not allow this action.',
  'restricted-mode':
    'Restricted mode: until two active Super Admins with MFA exist, only sign-in, your account and administrator management are available.',
  'step-up-required': 'Enter a current authenticator code to confirm this action.',
  'csrf-token-invalid': 'Your session could not be verified. Reload the page and try again.',
  'origin-not-allowed': 'The request did not come from the admin application. Reload the page.',
  'own-account': 'You cannot do this to your own account.',
  'last-super-admin': 'This would leave no active Super Admin, so it is not allowed.',
  'email-in-use':
    'An administrator with this email address already exists or existed. Email addresses are never reused.',
  'invalid-state': 'The current status does not allow this action. Reload the page and try again.',
  'not-found': 'It was not found: it may have been removed. Reload the page.',
  'invalid-code': 'The code is wrong or was already used. Wait for the next code and try again.',
  'invalid-credentials': 'The password or code is not correct.',
  'setup-link-invalid':
    'This setup link is not valid: it was already used, revoked or has expired. Ask a Super Admin for a new one.',
  'mfa-enrolment-required': 'Set up your authenticator first.',
  'mfa-required': 'Complete the sign-in with your authenticator code first.',
  'sharing-conflict':
    'The sender ID’s sharing does not allow this now: it may not be held by one organization, may already have an authorization or an operation in progress, a holder may not be a member, or the new terms would end earlier. Reload to see its current state.',
  'sender-id-conflict':
    'Another organization holds this sender ID or one that differs only in case or outer spaces. One organization at a time may hold a sender ID.',
};

/** A sentence describing why the request failed. */
export function problemMessage(
  error: unknown,
  fallback = 'The request failed. Try again.',
): string {
  if (error instanceof NetworkError) {
    return 'The server could not be reached. Check your connection and try again.';
  }
  if (!(error instanceof ApiError)) return fallback;
  switch (error.problemType) {
    case 'too-many-attempts':
      return `Too many attempts. Wait ${waitText(error.retryAfterSeconds)} and try again.`;
    case 'service-busy':
      return `The service is busy. Wait ${waitText(error.retryAfterSeconds)} and try again.`;
  }
  return MESSAGES[error.problemType] ?? fallback;
}

/** The server's message for one request field (validation-error), by JSON pointer, e.g. "/reason". */
export function fieldError(error: unknown, pointer: string): string | undefined {
  if (!(error instanceof ApiError) || error.problemType !== 'validation-error') return undefined;
  return error.problem?.errors?.find((e) => e.pointer === pointer)?.detail;
}

/** The server's message for one query parameter (validation-error), by name, e.g. "source_prefix". */
export function parameterError(error: unknown, name: string): string | undefined {
  if (!(error instanceof ApiError) || error.problemType !== 'validation-error') return undefined;
  return error.problem?.errors?.find((e) => e.parameter === name)?.detail;
}

export function isProblem(error: unknown, type: string): boolean {
  return error instanceof ApiError && error.problemType === type;
}
