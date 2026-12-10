import { Badge, Button, Card, Dialog, Icon } from '@sms/ui';
import {
  useCallback,
  useEffect,
  useId,
  useRef,
  useState,
  type ChangeEvent,
  type SyntheticEvent,
} from 'react';
import { Alert } from '../../components/feedback/Alert';
import { EmptyState } from '../../components/feedback/EmptyState';
import { Skeleton } from '../../components/feedback/Skeleton';
import { TextAreaField, TextField } from '../../components/form/Field';
import { PageHeader } from '../../components/layout/PageHeader';
import { ApiError, NetworkError, type OptOut } from '../../lib/api/client';
import { hasPermission, useSession, useSignedInSession } from '../auth/session';
import { MAX_FILE_BYTES, countText, parseRecipients } from '../blasts/recipients';
import { formatDateTime } from '../messages/status';

const PAGE_SIZE = 25;

/** The most numbers one request may add (the server refuses more). */
export const MAX_NUMBERS_PER_ADD = 10_000;

type ListState =
  | { status: 'loading' }
  | { status: 'error'; message: string }
  | { status: 'loaded'; entries: OptOut[]; nextCursor: string | null };

function loadError(error: unknown): string {
  return error instanceof NetworkError
    ? 'The server could not be reached. Check your connection and try again.'
    : 'The opt-out list could not be loaded. Try again.';
}

/**
 * The organization's opt-out list (Phase 4 Group 11, decision log §29): numbers that receive no message
 * from the organization, from this portal or through the API. Every role reads it; owners and senders add
 * numbers; only owners remove them, and every change is in the audit log. The platform's own list is not
 * shown here.
 */
export function OptOutsPage() {
  const session = useSignedInSession();
  const canAdd = hasPermission(session, 'messages:send');
  const canRemove = hasPermission(session, 'opt_outs:remove');
  const { api } = useSession();
  const [state, setState] = useState<ListState>({ status: 'loading' });
  const [reload, setReload] = useState(0);
  const [search, setSearch] = useState('');
  const [searched, setSearched] = useState<string | undefined>(undefined);
  const [loadingMore, setLoadingMore] = useState(false);
  const [moreError, setMoreError] = useState<string | undefined>(undefined);
  const [notice, setNotice] = useState<string | undefined>(undefined);
  const [removing, setRemoving] = useState<OptOut | undefined>(undefined);
  const [searchError, setSearchError] = useState<string | undefined>(undefined);
  const listHeading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    document.title = 'Opt-outs · Client Portal';
  }, []);

  useEffect(() => {
    let active = true;
    api
      .listOptOuts({
        limit: PAGE_SIZE,
        ...(searched !== undefined ? { phoneNumber: searched } : {}),
      })
      .then(
        (page) => {
          if (active)
            setState({ status: 'loaded', entries: page.data, nextCursor: page.next_cursor });
        },
        (error: unknown) => {
          if (!active) return;
          if (error instanceof ApiError && error.problemType === 'validation-error') {
            setSearchError('Enter a mobile number, for example 09171234567 or +639171234567.');
            setState({ status: 'loaded', entries: [], nextCursor: null });
            return;
          }
          setState({ status: 'error', message: loadError(error) });
        },
      );
    return () => {
      active = false;
    };
  }, [api, reload, searched]);

  const refresh = useCallback(() => {
    setState({ status: 'loading' });
    setMoreError(undefined);
    setReload((n) => n + 1);
  }, []);

  async function loadMore(cursor: string) {
    setLoadingMore(true);
    setMoreError(undefined);
    try {
      const page = await api.listOptOuts({
        limit: PAGE_SIZE,
        cursor,
        ...(searched !== undefined ? { phoneNumber: searched } : {}),
      });
      setState((current) =>
        current.status === 'loaded'
          ? {
              status: 'loaded',
              entries: [...current.entries, ...page.data],
              nextCursor: page.next_cursor,
            }
          : current,
      );
    } catch (error: unknown) {
      setMoreError(loadError(error));
    } finally {
      setLoadingMore(false);
    }
  }

  function onSearch(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    const value = search.trim();
    setSearchError(undefined);
    setNotice(undefined);
    setState({ status: 'loading' });
    setMoreError(undefined);
    setSearched(value === '' ? undefined : value);
    setReload((n) => n + 1);
  }

  const loaded = state.status === 'loaded' ? state : undefined;
  return (
    <div>
      <PageHeader
        title="Opt-outs"
        description="Numbers on this list receive no SMS from your organization, from this portal or through the API. Blasts skip them."
      />
      <div className="grid gap-6 lg:grid-cols-3 lg:items-start">
        <div className="space-y-4 lg:col-span-2">
          {notice !== undefined && <Alert tone="success" title={notice} />}
          <Card
            padding="none"
            footer={
              loaded !== undefined && loaded.nextCursor !== null ? (
                <div className="flex flex-wrap items-center justify-end gap-3">
                  {moreError !== undefined && (
                    <p role="alert" className="text-xs font-medium text-danger">
                      {moreError}
                    </p>
                  )}
                  <Button
                    variant="secondary"
                    size="sm"
                    loading={loadingMore}
                    onClick={() => {
                      if (loaded.nextCursor !== null) void loadMore(loaded.nextCursor);
                    }}
                  >
                    Load more
                  </Button>
                </div>
              ) : undefined
            }
          >
            <div className="border-b border-border px-4 py-3 sm:px-5">
              <h2 ref={listHeading} tabIndex={-1} className="sr-only">
                Opted-out numbers
              </h2>
              <form
                role="search"
                noValidate
                onSubmit={onSearch}
                className="flex flex-wrap items-end gap-2"
              >
                <div className="min-w-0 flex-1">
                  <TextField
                    label="Find a number"
                    name="phone_number"
                    inputMode="tel"
                    autoComplete="off"
                    value={search}
                    placeholder="09171234567"
                    onChange={(e) => {
                      setSearch(e.target.value);
                    }}
                    error={searchError}
                  />
                </div>
                <Button type="submit" variant="secondary">
                  Search
                </Button>
                <Button
                  variant="secondary"
                  onClick={refresh}
                  disabled={state.status === 'loading'}
                  aria-label="Refresh opt-outs"
                >
                  <Icon name="refresh" />
                  <span className="hidden sm:inline">Refresh</span>
                </Button>
              </form>
            </div>
            {state.status === 'loading' && (
              <div className="p-5">
                <Skeleton variant="table" lines={3} label="Loading the opt-out list…" />
              </div>
            )}
            {state.status === 'error' && (
              <div className="p-5">
                <Alert
                  tone="error"
                  title="Could not load the opt-out list"
                  action={
                    <Button variant="secondary" size="sm" onClick={refresh}>
                      Try again
                    </Button>
                  }
                >
                  {state.message}
                </Alert>
              </div>
            )}
            {loaded?.entries.length === 0 && (
              <EmptyState
                bare
                icon="ban"
                title={searched === undefined ? 'No opted-out numbers' : 'Number not found'}
              >
                {searched === undefined
                  ? 'Add numbers whose owners asked not to receive SMS from your organization.'
                  : 'This number is not on your organization’s opt-out list.'}
              </EmptyState>
            )}
            {loaded !== undefined && loaded.entries.length > 0 && (
              <OptOutTable
                entries={loaded.entries}
                canRemove={canRemove}
                onRemove={(entry) => {
                  setNotice(undefined);
                  setRemoving(entry);
                }}
              />
            )}
          </Card>
        </div>
        {canAdd ? (
          <AddNumbersCard
            onAdded={(message) => {
              setNotice(message);
              setSearch('');
              setSearched(undefined);
              refresh();
            }}
          />
        ) : (
          <Card heading="Adding numbers">
            <p className="text-sm text-text-muted">
              Your role can view the opt-out list. Ask an owner or a sender of your organization to
              add numbers.
            </p>
          </Card>
        )}
      </div>

      <RemoveOptOutDialog
        entry={removing}
        onClose={() => {
          setRemoving(undefined);
        }}
        onRemoved={(entry) => {
          setRemoving(undefined);
          setNotice(`${entry.phone_number} was removed from the opt-out list.`);
          setState((current) =>
            current.status === 'loaded'
              ? { ...current, entries: current.entries.filter((e) => e.id !== entry.id) }
              : current,
          );
          listHeading.current?.focus();
        }}
        onGone={() => {
          setRemoving(undefined);
          setNotice('That number was already removed. The list has been refreshed.');
          refresh();
        }}
      />
    </div>
  );
}

function addedByText(entry: OptOut): string {
  if (entry.added_via === 'api') return `API key …${entry.added_by.slice(-8)}`;
  return entry.added_by === '' ? 'A portal user' : entry.added_by;
}

/** Wide screens: a table. Small screens: each row becomes a stacked card. */
function OptOutTable({
  entries,
  canRemove,
  onRemove,
}: {
  entries: OptOut[];
  canRemove: boolean;
  onRemove: (entry: OptOut) => void;
}) {
  return (
    <table className="w-full text-left text-sm">
      <caption className="sr-only">Opted-out numbers, newest first</caption>
      <thead className="hidden border-b border-border bg-surface-subtle text-xs text-text-muted md:table-header-group">
        <tr>
          <th scope="col" className="py-2.5 pr-4 pl-5 font-medium">
            Number
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Added by
          </th>
          <th scope="col" className="px-4 py-2.5 font-medium">
            Added
          </th>
          {canRemove && (
            <th scope="col" className="py-2.5 pr-5 pl-4 text-right font-medium">
              <span className="sr-only">Actions</span>
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {entries.map((entry) => (
          <tr
            key={entry.id}
            className="grid grid-cols-2 gap-x-3 gap-y-1 border-t border-border px-4 py-3 transition-colors first:border-t-0 hover:bg-surface-subtle sm:px-5 md:table-row md:p-0"
          >
            <td className="col-span-2 font-mono font-medium text-text tabular-nums md:py-3 md:pr-4 md:pl-5">
              {entry.phone_number}
            </td>
            <td className="col-span-2 min-w-0 text-xs text-text-muted md:px-4 md:py-3 md:text-sm">
              <span className="md:hidden">Added by </span>
              <span className="break-all">{addedByText(entry)}</span>{' '}
              <Badge className="ml-1">{entry.added_via === 'api' ? 'API' : 'Portal'}</Badge>
            </td>
            <td className="col-span-2 text-xs text-text-muted tabular-nums md:px-4 md:py-3 md:text-sm md:whitespace-nowrap">
              {formatDateTime(entry.created_at, 'short')}
            </td>
            {canRemove && (
              <td className="col-span-2 pt-1 md:py-3 md:pr-5 md:pl-4 md:text-right">
                <Button
                  variant="danger-secondary"
                  size="sm"
                  aria-label={`Remove ${entry.phone_number} from the opt-out list`}
                  onClick={() => {
                    onRemove(entry);
                  }}
                >
                  Remove
                </Button>
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Add numbers by typing or pasting them, or from a CSV or text file. */
function AddNumbersCard({ onAdded }: { onAdded: (message: string) => void }) {
  const { api } = useSession();
  const fileId = useId();
  const [pasted, setPasted] = useState('');
  const [file, setFile] = useState<{ name: string; entries: string[] } | undefined>(undefined);
  const [fileError, setFileError] = useState<string | undefined>(undefined);
  const [error, setError] = useState<string | undefined>(undefined);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const [adding, setAdding] = useState(false);
  const inFlight = useRef(false);

  const entries = file?.entries ?? parseRecipients(pasted, 'pasted').entries;

  async function onFile(event: ChangeEvent<HTMLInputElement>) {
    const chosen = event.target.files?.[0];
    event.target.value = ''; // choosing the same file again reads it again
    setFileError(undefined);
    setError(undefined);
    if (chosen === undefined) return;
    if (chosen.size > MAX_FILE_BYTES) {
      setFileError('The file is larger than 3 MB. Split it into smaller files.');
      return;
    }
    try {
      const parsed = parseRecipients(await chosen.text(), 'csv');
      if (parsed.entries.length === 0) {
        setFileError(
          'The file holds no phone numbers. Put one number per line, or in the first column.',
        );
        return;
      }
      setFile({ name: chosen.name, entries: parsed.entries });
    } catch {
      setFileError('The file could not be read. Save it as CSV or plain text and try again.');
    }
  }

  async function onSubmit(event: SyntheticEvent<HTMLFormElement>) {
    event.preventDefault();
    if (inFlight.current) return;
    setFailure(undefined);
    if (entries.length === 0) {
      setError('Enter at least one mobile number.');
      return;
    }
    if (entries.length > MAX_NUMBERS_PER_ADD) {
      setError(
        `At most ${MAX_NUMBERS_PER_ADD.toLocaleString('en-PH')} numbers can be added at once. Split the list.`,
      );
      return;
    }
    inFlight.current = true;
    setAdding(true);
    try {
      const result = await api.addOptOuts(entries);
      setPasted('');
      setFile(undefined);
      setError(undefined);
      const parts = [`${countText(result.added_count, 'number', 'numbers')} added`];
      if (result.already_listed_count > 0) {
        parts.push(`${result.already_listed_count.toLocaleString('en-PH')} already on the list`);
      }
      if (result.duplicate_count > 0) {
        parts.push(`${countText(result.duplicate_count, 'duplicate', 'duplicates')} ignored`);
      }
      onAdded(`${parts.join(' · ')}.`);
    } catch (e: unknown) {
      if (e instanceof ApiError && e.problemType === 'validation-error') {
        const invalid = (e.problem?.errors ?? []).filter((f) =>
          f.pointer?.startsWith('/phone_numbers/'),
        );
        setError(
          invalid.length > 0
            ? `${countText(invalid.length, 'entry is', 'entries are')} not a valid Philippine mobile number${firstInvalid(invalid, entries)}. Nothing was added.`
            : (e.problem?.detail ?? 'The numbers could not be added.'),
        );
      } else if (e instanceof ApiError && e.problemType === 'payload-too-large') {
        setError('The list is too large. Split it into smaller lists.');
      } else if (!(e instanceof ApiError && e.status === 401)) {
        // Adding the same numbers again is harmless: numbers already listed are left unchanged.
        setFailure(
          e instanceof NetworkError
            ? 'The server could not be reached. Check your connection and add the numbers again.'
            : 'The numbers could not be added. Try again.',
        );
      }
    } finally {
      inFlight.current = false;
      setAdding(false);
    }
  }

  return (
    <Card heading="Add numbers" description="Owners and senders can add numbers.">
      <form noValidate onSubmit={(e) => void onSubmit(e)} className="space-y-4">
        {failure !== undefined && <Alert tone="error" title={failure} />}
        {file === undefined ? (
          <TextAreaField
            label="Mobile numbers"
            name="phone_numbers"
            rows={5}
            value={pasted}
            placeholder={'09171234567\n+639181234567'}
            onChange={(e) => {
              setPasted(e.target.value);
              setError(undefined);
            }}
            error={error}
            hint={
              <span aria-live="polite">
                One number per line, or separated by commas.{' '}
                {entries.length > 0 && (
                  <span className="tabular-nums">
                    {countText(entries.length, 'entry', 'entries')}.
                  </span>
                )}
              </span>
            }
          />
        ) : (
          <div className="space-y-1.5">
            <p className="text-sm font-medium text-text">Mobile numbers</p>
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-control border border-border bg-surface-subtle px-3 py-2">
              <p className="min-w-0 text-sm text-text">
                <span className="font-medium break-all">{file.name}</span>
                <span className="text-text-muted tabular-nums">
                  {' '}
                  · {countText(file.entries.length, 'entry', 'entries')}
                </span>
              </p>
              <Button
                variant="secondary"
                size="sm"
                disabled={adding}
                onClick={() => {
                  setFile(undefined);
                  setError(undefined);
                }}
              >
                Remove file
              </Button>
            </div>
            {error !== undefined && <p className="text-xs font-medium text-danger">{error}</p>}
          </div>
        )}
        <div className="space-y-1.5">
          <label htmlFor={fileId} className="block text-sm font-medium text-text">
            Or upload a file
          </label>
          <input
            id={fileId}
            type="file"
            accept=".csv,.txt,text/csv,text/plain"
            onChange={(e) => void onFile(e)}
            aria-describedby={`${fileId}-hint`}
            className="block w-full text-sm text-text-muted file:mr-3 file:rounded-control file:border file:border-border-strong file:bg-surface file:px-3 file:py-1.5 file:text-sm file:font-medium file:text-text hover:file:bg-surface-subtle"
          />
          <p id={`${fileId}-hint`} className="text-xs text-text-muted">
            CSV or text, up to {MAX_NUMBERS_PER_ADD.toLocaleString('en-PH')} numbers: one per line,
            or in the first column.
          </p>
          {fileError !== undefined && (
            <p role="alert" className="text-xs font-medium text-danger">
              {fileError}
            </p>
          )}
        </div>
        <div className="flex justify-end border-t border-border pt-4">
          <Button type="submit" loading={adding}>
            {!adding && <Icon name="plus" />}
            {adding ? 'Adding…' : 'Add to opt-out list'}
          </Button>
        </div>
      </form>
    </Card>
  );
}

/** " (the first is “…”)" for the first invalid entry the server pointed at ("" if unknown). */
function firstInvalid(errors: { pointer?: string }[], entries: string[]): string {
  const index = Number(errors[0]?.pointer?.slice('/phone_numbers/'.length));
  const value = Number.isInteger(index) ? entries[index] : undefined;
  return value === undefined ? '' : ` (the first is “${value}”)`;
}

/** Confirmation before removing a number: messages to it are allowed again afterwards. */
function RemoveOptOutDialog({
  entry,
  onClose,
  onRemoved,
  onGone,
}: {
  entry: OptOut | undefined;
  onClose: () => void;
  onRemoved: (entry: OptOut) => void;
  /** The entry no longer exists (another owner removed it, for example). */
  onGone: () => void;
}) {
  const { api } = useSession();
  const [removing, setRemoving] = useState(false);
  const [failure, setFailure] = useState<string | undefined>(undefined);
  const inFlight = useRef(false);
  const [shownFor, setShownFor] = useState<string | undefined>(undefined);
  if (shownFor !== entry?.id) {
    setShownFor(entry?.id);
    setFailure(undefined);
  }

  async function remove(target: OptOut) {
    if (inFlight.current) return;
    inFlight.current = true;
    setRemoving(true);
    setFailure(undefined);
    try {
      await api.removeOptOut(target.id);
      onRemoved(target);
    } catch (error: unknown) {
      if (error instanceof ApiError && error.status === 404) {
        onGone();
      } else if (error instanceof ApiError && error.status === 403) {
        setFailure('Only organization owners can remove numbers from the opt-out list.');
      } else if (!(error instanceof ApiError && error.status === 401)) {
        setFailure(
          error instanceof NetworkError
            ? 'The server could not be reached. Check your connection and try again.'
            : 'The number could not be removed. Try again.',
        );
      }
    } finally {
      inFlight.current = false;
      setRemoving(false);
    }
  }

  return (
    <Dialog
      open={entry !== undefined}
      onClose={onClose}
      dismissible={!removing}
      title={
        entry !== undefined ? `Remove ${entry.phone_number}?` : 'Remove from the opt-out list?'
      }
      description="Your organization will be able to send SMS to this number again. Remove a number only when its owner has agreed to receive messages. The removal is recorded in the audit log."
      footer={
        entry !== undefined && (
          <>
            <Button variant="secondary" disabled={removing} onClick={onClose}>
              Cancel
            </Button>
            <Button variant="danger" loading={removing} onClick={() => void remove(entry)}>
              {removing ? 'Removing…' : 'Remove number'}
            </Button>
          </>
        )
      }
    >
      {failure !== undefined && <Alert tone="error" title={failure} />}
    </Dialog>
  );
}
