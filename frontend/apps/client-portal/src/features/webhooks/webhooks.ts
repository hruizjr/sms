import {
  ApiError,
  NetworkError,
  type MessageStatus,
  type WebhookDelivery,
} from '../../lib/api/client';

/** At most 5 endpoints per organization (decision log §30, G12-1). */
export const MAX_ENDPOINTS = 5;
export const MAX_DESCRIPTION = 100;
export const MAX_URL = 2048;

/** A user-facing message for a failed callback endpoint request. */
export function webhookErrorMessage(error: unknown, fallback: string): string {
  if (error instanceof NetworkError) {
    return 'The server could not be reached. Check your connection and try again.';
  }
  if (error instanceof ApiError) {
    switch (error.problemType) {
      case 'forbidden':
        return 'Your role does not allow managing status callbacks.';
      case 'service-busy':
        return 'The service is busy and could not check your password. Nothing was changed. Try again in a moment.';
      case 'webhooks-unavailable':
        return 'Status callbacks are not available on the platform yet. Nothing was changed.';
      case 'endpoint-limit-reached':
        return `Your organization already has ${String(MAX_ENDPOINTS)} endpoints. Delete one first.`;
      case 'endpoint-disabled':
        return 'Enable the endpoint before sending a test event.';
    }
  }
  return fallback;
}

/** Why the last attempt failed, in words (contract WebhookDelivery.last_error). */
const ERROR_LABELS: Record<string, string> = {
  timeout: 'No answer within 10 seconds',
  connection_error: 'Could not connect',
  tls_error: 'TLS (certificate) error',
  blocked_destination: 'The host resolved to a private or refused address',
  redirect: 'Redirect (not followed)',
  http_status: 'Error response',
  endpoint_disabled: 'Endpoint disabled',
  internal_error: 'Platform error',
};

export function deliveryErrorLabel(d: WebhookDelivery): string | undefined {
  if (d.last_error === null) return undefined;
  const label = ERROR_LABELS[d.last_error] ?? d.last_error;
  return d.last_error === 'http_status' && d.last_response_status !== null
    ? `${label} (HTTP ${String(d.last_response_status)})`
    : label;
}

export const STATUS_WORDS: Record<MessageStatus, string> = {
  accepted: 'Accepted',
  provider_accepted: 'Provider accepted',
  submission_uncertain: 'Submission uncertain',
  delivered: 'Delivered',
  undelivered: 'Undelivered',
  unknown: 'Unknown',
  rejected: 'Rejected',
  failed: 'Failed',
};

/** What a delivery announced: a message's new status, or a test event. */
export function deliveryEventLabel(d: WebhookDelivery): string {
  if (d.event_type === 'webhook.test') return 'Test event';
  return d.status !== null ? `Status: ${STATUS_WORDS[d.status]}` : 'Status change';
}
