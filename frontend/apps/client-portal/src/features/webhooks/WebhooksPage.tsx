import { Button, Icon } from '@sms/ui';
import { useCallback, useEffect, useRef, useState } from 'react';
import { Alert } from '../../components/feedback/Alert';
import { EmptyState } from '../../components/feedback/EmptyState';
import { Skeleton } from '../../components/feedback/Skeleton';
import { PageHeader } from '../../components/layout/PageHeader';
import {
  NetworkError,
  type WebhookEndpoint,
  type WebhookEndpointWithSecret,
} from '../../lib/api/client';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { AddEndpointDialog } from './AddEndpointDialog';
import { DeleteEndpointDialog } from './DeleteEndpointDialog';
import { EditDescriptionDialog } from './EditDescriptionDialog';
import { EndpointCard } from './EndpointCard';
import { NewSecretPanel } from './NewSecretPanel';
import { RotateSecretDialog } from './RotateSecretDialog';
import { MAX_ENDPOINTS } from './webhooks';

type ListState =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'loaded'; endpoints: WebhookEndpoint[]; available: boolean };

/**
 * Status callbacks (owners only; Phase 4 Group 12): the organization's endpoints, which receive a signed POST for
 * every change of a message's status, and their delivery logs. A new or replaced signing secret is held in memory
 * by this page only until the owner dismisses it or leaves the page.
 */
export function WebhooksPage() {
  const session = useSignedInSession();
  useEffect(() => {
    document.title = 'Status callbacks · Client Portal';
  }, []);

  return (
    <div>
      <PageHeader
        title="Status callbacks"
        description="Your systems can receive a signed callback each time one of your messages changes status, instead of polling for it."
      />
      {hasPermission(session, 'webhooks:manage') ? (
        <Endpoints />
      ) : (
        <Alert tone="info" title="Only organization owners can manage status callbacks">
          Ask an owner of your organization’s account to add or change callback endpoints.
        </Alert>
      )}
    </div>
  );
}

function Endpoints() {
  const { api } = useSession();
  const [state, setState] = useState<ListState>({ status: 'loading' });
  const [reload, setReload] = useState(0);
  const [adding, setAdding] = useState(false);
  const [secret, setSecret] = useState<
    { result: WebhookEndpointWithSecret; rotated: boolean } | undefined
  >(undefined);
  const [editing, setEditing] = useState<WebhookEndpoint | undefined>(undefined);
  const [rotating, setRotating] = useState<WebhookEndpoint | undefined>(undefined);
  const [deleting, setDeleting] = useState<WebhookEndpoint | undefined>(undefined);
  const [notice, setNotice] = useState<string | undefined>(undefined);
  const addButton = useRef<HTMLButtonElement>(null);
  const focusAdd = useRef(false);

  useEffect(() => {
    if (!focusAdd.current || secret !== undefined || deleting !== undefined) return;
    focusAdd.current = false;
    addButton.current?.focus();
  }, [secret, deleting]);

  useEffect(() => {
    let active = true;
    api.listWebhookEndpoints().then(
      (list) => {
        if (active)
          setState({ status: 'loaded', endpoints: list.data, available: list.callbacks_available });
      },
      (error: unknown) => {
        if (!active) return;
        setState({
          status: 'error',
          message:
            error instanceof NetworkError
              ? 'The server could not be reached. Check your connection and try again.'
              : 'Your callback endpoints could not be loaded. Try again.',
        });
      },
    );
    return () => {
      active = false;
    };
  }, [api, reload]);

  const refresh = useCallback(() => {
    setState({ status: 'loading' });
    setReload((n) => n + 1);
  }, []);

  function upsert(endpoint: WebhookEndpoint) {
    setState((current) => {
      if (current.status !== 'loaded') return current;
      const exists = current.endpoints.some((e) => e.id === endpoint.id);
      return {
        ...current,
        endpoints: exists
          ? current.endpoints.map((e) => (e.id === endpoint.id ? endpoint : e))
          : [...current.endpoints, endpoint],
      };
    });
  }

  function removeFromList(id: string) {
    setState((current) =>
      current.status === 'loaded'
        ? { ...current, endpoints: current.endpoints.filter((e) => e.id !== id) }
        : current,
    );
  }

  const gone = () => {
    setEditing(undefined);
    setRotating(undefined);
    setNotice('That endpoint no longer exists. The list has been refreshed.');
    refresh();
  };

  const full = state.status === 'loaded' && state.endpoints.length >= MAX_ENDPOINTS;
  const addAction = state.status === 'loaded' && state.available && (
    <Button
      ref={addButton}
      disabled={full}
      onClick={() => {
        setNotice(undefined);
        setAdding(true);
      }}
    >
      <Icon name="plus" />
      Add endpoint
    </Button>
  );

  return (
    <div className="space-y-6">
      {secret !== undefined && (
        <NewSecretPanel
          result={secret.result}
          rotated={secret.rotated}
          onDone={() => {
            focusAdd.current = true;
            setSecret(undefined);
          }}
        />
      )}

      {notice !== undefined && <Alert tone="success" title={notice} />}

      {state.status === 'loading' && (
        <Skeleton variant="table" lines={3} label="Loading callback endpoints…" />
      )}

      {state.status === 'error' && (
        <Alert
          tone="error"
          title="Could not load callback endpoints"
          action={
            <Button variant="secondary" size="sm" onClick={refresh}>
              Try again
            </Button>
          }
        >
          {state.message}
        </Alert>
      )}

      {state.status === 'loaded' && !state.available && (
        <Alert tone="warning" title="Status callbacks are not available yet">
          The platform is not configured to send callbacks. Existing endpoints can be viewed,
          disabled and deleted, but new endpoints cannot be added.
        </Alert>
      )}

      {state.status === 'loaded' && state.endpoints.length === 0 && (
        <EmptyState icon="link" title="No callback endpoints yet" action={addAction}>
          Add an https endpoint of your system. Each time one of your messages changes status, the
          platform sends it a signed POST with the message’s new status.
        </EmptyState>
      )}

      {state.status === 'loaded' && state.endpoints.length > 0 && (
        <section aria-labelledby="endpoints-heading" className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 id="endpoints-heading" className="text-base font-semibold text-text">
                Endpoints
              </h2>
              <p className="text-sm text-text-muted">
                {state.endpoints.length} of {MAX_ENDPOINTS}
                {full && ' · Delete an endpoint to add another.'}
              </p>
            </div>
            {addAction}
          </div>
          {state.endpoints.map((endpoint) => (
            <EndpointCard
              key={endpoint.id}
              endpoint={endpoint}
              callbacksAvailable={state.available}
              onChanged={upsert}
              onGone={gone}
              onEdit={() => {
                setNotice(undefined);
                setEditing(endpoint);
              }}
              onRotate={() => {
                setNotice(undefined);
                setRotating(endpoint);
              }}
              onDelete={() => {
                setNotice(undefined);
                setDeleting(endpoint);
              }}
            />
          ))}
          <p className="text-xs text-text-muted">
            Callbacks are sent at least once and may arrive out of order: deduplicate them by{' '}
            <code className="font-mono">webhook-id</code> and order them by{' '}
            <code className="font-mono">status_updated_at</code>. A failed callback is retried for
            24 hours; the message’s status can always be read in the portal or through the API.
          </p>
        </section>
      )}

      <AddEndpointDialog
        open={adding}
        onClose={() => {
          setAdding(false);
        }}
        onCreated={(result) => {
          setAdding(false);
          setSecret({ result, rotated: false });
          upsert(result.webhook_endpoint);
        }}
      />
      <EditDescriptionDialog
        endpoint={editing}
        onClose={() => {
          setEditing(undefined);
        }}
        onSaved={(endpoint) => {
          setEditing(undefined);
          upsert(endpoint);
          setNotice('Description saved.');
        }}
        onGone={gone}
      />
      <RotateSecretDialog
        endpoint={rotating}
        onClose={() => {
          setRotating(undefined);
        }}
        onRotated={(result) => {
          setRotating(undefined);
          setSecret({ result, rotated: true });
          upsert(result.webhook_endpoint);
        }}
        onGone={gone}
      />
      <DeleteEndpointDialog
        endpoint={deleting}
        onClose={() => {
          setDeleting(undefined);
        }}
        onDeleted={(endpoint) => {
          focusAdd.current = true;
          setDeleting(undefined);
          removeFromList(endpoint.id);
          setNotice('Endpoint deleted.');
        }}
      />
    </div>
  );
}
