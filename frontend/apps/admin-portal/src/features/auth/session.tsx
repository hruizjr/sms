import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import {
  ApiError,
  createAdminApiClient,
  type AdminApiClient,
  type SecondFactor,
  type Session,
  type Transport,
} from '../../lib/api/client';

/*
 * The administrator's session (DG-3, G8-33 to G8-36). The browser keeps nothing but what is in memory
 * here: the session itself is the HttpOnly cookie __Host-sms_admin_session managed by cmd/admin, and the
 * CSRF token lives in this provider's closure. A 401 from any request (idle or absolute expiry, sign-out
 * elsewhere, revocation) returns the application to the sign-in page centrally.
 *
 * Stages: a correct password starts a pre-MFA session (5 minutes), in which the administrator either
 * enters a second factor or, after an MFA reset, enrols a new authenticator. Only a full session reaches
 * the application's pages.
 */

export type SessionState =
  | { status: 'loading' }
  | { status: 'unavailable' }
  | { status: 'signed-out'; notice?: string }
  | { status: 'pre-mfa'; session: Session }
  | { status: 'signed-in'; session: Session };

type SessionContextValue = {
  state: SessionState;
  api: AdminApiClient;
  signIn: (email: string, password: string) => Promise<void>;
  completeSignIn: (factor: SecondFactor) => Promise<void>;
  /** Adopts the full session returned by a confirmed enrolment. */
  adopt: (session: Session) => void;
  /** Reads the session again (after a step-up or a change of recovery codes). */
  refresh: () => Promise<void>;
  signOut: () => Promise<void>;
  /** Ends the session locally after the server refused it (for example a pre-MFA session expired). */
  expire: () => void;
  retry: () => void;
};

const SessionContext = createContext<SessionContextValue | null>(null);

export const SESSION_ENDED_NOTICE = 'Your session has ended. Please sign in again.';

function stateFor(session: Session): SessionState {
  return session.stage === 'full'
    ? { status: 'signed-in', session }
    : { status: 'pre-mfa', session };
}

/** Provides the session and the API client. The transport is fixed for the provider's lifetime. */
export function SessionProvider({
  transport,
  children,
}: {
  transport: Transport;
  children: ReactNode;
}) {
  const [state, setState] = useState<SessionState>({ status: 'loading' });
  const [attempt, setAttempt] = useState(0);

  // The CSRF token lives in this closure (memory only), shared by the client and the callbacks.
  const [{ api, setCsrf }] = useState(() => {
    let token: string | undefined;
    const client = createAdminApiClient({
      transport,
      csrfToken: () => token,
      onUnauthenticated: () => {
        token = undefined;
        setState((current) =>
          current.status === 'signed-in' || current.status === 'pre-mfa'
            ? { status: 'signed-out', notice: SESSION_ENDED_NOTICE }
            : current,
        );
      },
    });
    return {
      api: client,
      setCsrf: (value: string | undefined) => {
        token = value;
      },
    };
  });

  const apply = useCallback(
    (session: Session) => {
      setCsrf(session.csrf_token);
      setState(stateFor(session));
    },
    [setCsrf],
  );

  useEffect(() => {
    let active = true;
    api.getSession().then(
      (session) => {
        if (active) apply(session);
      },
      (error: unknown) => {
        if (!active) return;
        setState(
          error instanceof ApiError && (error.status === 401 || error.status === 403)
            ? { status: 'signed-out' }
            : { status: 'unavailable' },
        );
      },
    );
    return () => {
      active = false;
    };
  }, [api, apply, attempt]);

  const signIn = useCallback(
    async (email: string, password: string) => {
      apply(await api.signIn(email, password));
    },
    [api, apply],
  );

  const completeSignIn = useCallback(
    async (factor: SecondFactor) => {
      apply(await api.completeSignIn(factor));
    },
    [api, apply],
  );

  const refresh = useCallback(async () => {
    apply(await api.getSession());
  }, [api, apply]);

  const expire = useCallback(() => {
    setCsrf(undefined);
    setState({ status: 'signed-out', notice: SESSION_ENDED_NOTICE });
  }, [setCsrf]);

  const signOut = useCallback(async () => {
    try {
      await api.signOut();
    } finally {
      setCsrf(undefined);
      setState({ status: 'signed-out' });
    }
  }, [api, setCsrf]);

  const retry = useCallback(() => {
    setState({ status: 'loading' });
    setAttempt((n) => n + 1);
  }, []);

  const value = useMemo(
    () => ({ state, api, signIn, completeSignIn, adopt: apply, refresh, signOut, expire, retry }),
    [state, api, signIn, completeSignIn, apply, refresh, signOut, expire, retry],
  );
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>;
}

export function useSession(): SessionContextValue {
  const value = useContext(SessionContext);
  if (value === null) {
    throw new Error('useSession must be used inside <SessionProvider>');
  }
  return value;
}

/** The full session; for components rendered only when signed in. */
export function useSignedInSession(): Session {
  const { state } = useSession();
  if (state.status !== 'signed-in') {
    throw new Error('useSignedInSession used without a signed-in session');
  }
  return state.session;
}
