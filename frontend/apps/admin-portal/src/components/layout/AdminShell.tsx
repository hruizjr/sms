import { Link } from '@sms/ui/router';
import { Alert, Badge, Icon, type BadgeTone, type IconName, SkipLink } from '@sms/ui';
import { useEffect, useId, useRef, useState, type ReactNode } from 'react';
import type { AdminPermission, Session } from '../../lib/api/client';
import { ENVIRONMENT_LABELS, ROLE_LABELS } from '../../lib/format';
import { BrandMark } from './BrandMark';

export const MAIN_CONTENT_ID = 'main-content';

export type AdminShellProps = {
  /** The signed-in session; without it the page is a centred, navigation-free layout. */
  session?: Session;
  /** The current path, to mark the current navigation item. */
  path?: string;
  onSignOut?: () => Promise<void>;
  children: ReactNode;
};

type NavItem = {
  to: string;
  label: string;
  icon: IconName;
  /** Shown only with this permission; undefined: every administrator (their own account). */
  permission: AdminPermission | undefined;
  isCurrent: (path: string) => boolean;
};

type NavSection = { label: string; items: NavItem[] };

/*
 * Pull request 8.2 has the administrators and the administrator's own account; 8.3 adds the
 * organizations, whose pages hold their rate limits and quotas; 8.4 adds the security events and the
 * platform audit; 8.5a adds the sender ID review queue and 8.5b the sharing authorizations (G8-85, G8-88). An item is shown only when the session has its permission; the server enforces
 * every permission regardless.
 */
const NAV: NavSection[] = [
  {
    label: 'Customers',
    items: [
      {
        to: '/organizations',
        label: 'Organizations',
        icon: 'building',
        permission: 'tenants:read',
        isCurrent: (p) => p.startsWith('/organizations'),
      },
      {
        to: '/sender-id-requests',
        label: 'Sender ID requests',
        icon: 'check',
        permission: 'sender_ids:read',
        isCurrent: (p) => p.startsWith('/sender-id-requests'),
      },
      {
        to: '/sender-id-sharing',
        label: 'Sender ID sharing',
        icon: 'users',
        permission: 'sender_ids:read',
        isCurrent: (p) => p.startsWith('/sender-id-sharing'),
      },
    ],
  },
  {
    label: 'Platform',
    items: [
      {
        to: '/administrators',
        label: 'Administrators',
        icon: 'users',
        permission: 'admin_users:read',
        isCurrent: (p) => p.startsWith('/administrators'),
      },
      {
        to: '/security-events',
        label: 'Security events',
        icon: 'shield',
        permission: 'security_events:read',
        isCurrent: (p) => p.startsWith('/security-events'),
      },
      {
        to: '/platform-audit',
        label: 'Platform audit',
        icon: 'clock',
        permission: 'platform_audit:read',
        isCurrent: (p) => p.startsWith('/platform-audit'),
      },
    ],
  },
  {
    label: 'You',
    items: [
      {
        to: '/account',
        label: 'Your account',
        icon: 'user',
        permission: undefined,
        isCurrent: (p) => p.startsWith('/account'),
      },
    ],
  },
];

const ENVIRONMENT_TONES: Record<Session['environment'], BadgeTone> = {
  production: 'danger',
  test: 'warning',
  development: 'info',
};

/** The environment the server reports (DG-9.3), so a production session is never mistaken. */
export function EnvironmentBadge({ session }: { session: Session }) {
  return (
    <Badge tone={ENVIRONMENT_TONES[session.environment]}>
      <span className="sr-only">Environment: </span>
      {ENVIRONMENT_LABELS[session.environment]}
    </Badge>
  );
}

/** Recovery codes left at or below which the administrator is asked to replace them. */
export const LOW_RECOVERY_CODES = 2;

/** Controls on the dark navigation surface: their own hover colours and focus indicator. */
const navControl =
  'flex min-h-9 w-full items-center gap-3 rounded-control px-3 text-sm font-medium transition-colors focus-visible:outline-nav-focus';

/**
 * Page structure: skip link; a banner with the product, the navigation and the account; and the
 * main content. Wide screens (1024 px and up) have a fixed dark sidebar. Smaller screens have a top
 * bar whose menu button opens the same navigation in a modal panel.
 */
export function AdminShell({ session, path = '', onSignOut, children }: AdminShellProps) {
  if (session === undefined) {
    return (
      <div className="flex min-h-dvh flex-col bg-surface-muted font-sans text-text">
        <SkipLink targetId={MAIN_CONTENT_ID}>Skip to main content</SkipLink>
        <header className="px-4 pt-10 sm:pt-16">
          <div className="mx-auto flex max-w-sm items-center justify-center">
            <BrandMark />
          </div>
        </header>
        <main
          id={MAIN_CONTENT_ID}
          tabIndex={-1}
          className="mx-auto w-full max-w-sm flex-1 px-4 py-8 focus:outline-none"
        >
          {children}
        </main>
      </div>
    );
  }
  return (
    <SignedInShell session={session} path={path} onSignOut={onSignOut}>
      {children}
    </SignedInShell>
  );
}

function SignedInShell({
  session,
  path,
  onSignOut,
  children,
}: {
  session: Session;
  path: string;
  onSignOut: (() => Promise<void>) | undefined;
  children: ReactNode;
}) {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuId = useId();

  // Close the small-screen menu after navigating.
  const [menuPath, setMenuPath] = useState(path);
  if (menuPath !== path) {
    setMenuPath(path);
    setMenuOpen(false);
  }

  return (
    <div className="min-h-dvh bg-surface-muted font-sans text-text">
      <SkipLink targetId={MAIN_CONTENT_ID}>Skip to main content</SkipLink>
      <header className="sticky top-0 z-20 lg:fixed lg:inset-y-0 lg:left-0 lg:w-60">
        <div className="flex h-14 items-center justify-between gap-3 bg-nav px-4 lg:hidden">
          <div className="flex min-w-0 items-center gap-2">
            <BrandMark tone="inverse" />
            <EnvironmentBadge session={session} />
          </div>
          <button
            type="button"
            aria-haspopup="dialog"
            aria-expanded={menuOpen}
            aria-controls={menuId}
            onClick={() => {
              setMenuOpen(true);
            }}
            className="flex size-9 items-center justify-center rounded-control text-nav-foreground transition-colors hover:bg-nav-raised hover:text-nav-active-foreground focus-visible:outline-nav-focus"
          >
            <Icon name="menu" className="size-5" />
            <span className="sr-only">Open menu</span>
          </button>
        </div>

        <div className="hidden h-full bg-nav lg:block">
          <Navigation session={session} path={path} onSignOut={onSignOut} />
        </div>

        <MenuPanel
          id={menuId}
          open={menuOpen}
          onClose={() => {
            setMenuOpen(false);
          }}
        >
          <Navigation
            session={session}
            path={path}
            onSignOut={onSignOut}
            onClose={() => {
              setMenuOpen(false);
            }}
          />
        </MenuPanel>
      </header>

      <div className="lg:pl-60">
        <main
          id={MAIN_CONTENT_ID}
          tabIndex={-1}
          className="mx-auto w-full max-w-7xl space-y-6 px-4 py-6 focus:outline-none sm:px-6 lg:px-8 lg:py-8"
        >
          <SessionNotices session={session} />
          <div>{children}</div>
        </main>
      </div>
    </div>
  );
}

/**
 * The small-screen menu: a modal panel on the native <dialog> element, so the browser keeps focus
 * inside it, makes the page behind it inert, and returns focus to the menu button when it closes.
 * It closes with Escape, the close button, a click outside the panel, or navigation.
 */
function MenuPanel({
  id,
  open,
  onClose,
  children,
}: {
  id: string;
  open: boolean;
  onClose: () => void;
  children: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (dialog === null) return;
    if (open && !dialog.open) {
      dialog.showModal();
      // Start on the current page's link, else the first control.
      (
        dialog.querySelector<HTMLElement>('[aria-current="page"]') ??
        dialog.querySelector<HTMLElement>('a, button')
      )?.focus();
    }
    if (!open && dialog.open) dialog.close();
  }, [open]);

  useEffect(() => {
    const dialog = ref.current;
    if (dialog === null) return;
    function onCancel(event: Event) {
      event.preventDefault();
      onClose();
    }
    dialog.addEventListener('cancel', onCancel);
    return () => {
      dialog.removeEventListener('cancel', onCancel);
    };
  }, [onClose]);

  return (
    <dialog
      ref={ref}
      id={id}
      aria-label="Menu"
      onClick={(event) => {
        // A click on the backdrop targets the dialog element itself; the panel fills the rest.
        if (event.target === event.currentTarget) onClose();
      }}
      className="m-0 h-dvh max-h-none w-full max-w-xs bg-nav p-0 text-nav-foreground shadow-xl backdrop:bg-text/50 lg:hidden"
    >
      {open && children}
    </dialog>
  );
}

function Navigation({
  session,
  path,
  onSignOut,
  onClose,
}: {
  session: Session;
  path: string;
  onSignOut: (() => Promise<void>) | undefined;
  /** In the small-screen menu: closes it. */
  onClose?: () => void;
}) {
  const [signingOut, setSigningOut] = useState(false);
  const sections = NAV.map((section) => ({
    ...section,
    items: section.items.filter(
      (item) => item.permission === undefined || session.permissions.includes(item.permission),
    ),
  })).filter((section) => section.items.length > 0);
  const role = ROLE_LABELS[session.role];

  return (
    <div className="flex h-full flex-col">
      <div className="flex h-14 shrink-0 items-center justify-between gap-3 border-b border-nav-raised px-5 lg:h-16">
        <BrandMark tone="inverse" />
        {onClose !== undefined && (
          <button
            type="button"
            onClick={onClose}
            className="-mr-2 flex size-9 items-center justify-center rounded-control text-nav-foreground transition-colors hover:bg-nav-raised hover:text-nav-active-foreground focus-visible:outline-nav-focus"
          >
            <Icon name="x" className="size-5" />
            <span className="sr-only">Close menu</span>
          </button>
        )}
      </div>

      <div className="px-3 pt-4">
        <div className="flex items-center justify-between gap-3 rounded-control border border-nav-raised px-3 py-2.5">
          <p className="text-xs text-nav-muted">Environment</p>
          <EnvironmentBadge session={session} />
        </div>
      </div>

      <nav aria-label="Main" className="flex-1 space-y-6 overflow-y-auto px-3 py-5">
        {sections.map((section) => (
          <div key={section.label}>
            <p className="mb-1.5 px-3 text-xs font-medium tracking-wide text-nav-muted uppercase">
              {section.label}
            </p>
            <ul className="space-y-0.5">
              {section.items.map((item) => {
                const current = item.isCurrent(path);
                return (
                  <li key={item.to}>
                    <Link
                      to={item.to}
                      aria-current={current ? 'page' : undefined}
                      className={`relative ${navControl} ${
                        current
                          ? 'bg-nav-raised text-nav-active-foreground'
                          : 'text-nav-foreground hover:bg-nav-raised hover:text-nav-active-foreground'
                      }`}
                    >
                      {current && (
                        <span
                          aria-hidden="true"
                          className="absolute inset-y-2 left-0 w-0.5 rounded-full bg-nav-focus"
                        />
                      )}
                      <Icon name={item.icon} />
                      {item.label}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      <div className="shrink-0 border-t border-nav-raised p-3">
        <div className="flex items-center gap-3 px-3 py-2">
          <span
            aria-hidden="true"
            className="flex size-8 shrink-0 items-center justify-center rounded-full bg-nav-raised text-xs font-semibold text-nav-active-foreground uppercase"
          >
            {session.email.slice(0, 1)}
          </span>
          <div className="min-w-0 text-sm">
            <p className="truncate font-medium text-nav-active-foreground" title={session.email}>
              {session.email}
            </p>
            <p className="text-xs text-nav-muted">
              <span className="sr-only">Role: </span>
              {role}
            </p>
          </div>
        </div>
        {onSignOut !== undefined && (
          <button
            type="button"
            disabled={signingOut}
            aria-busy={signingOut || undefined}
            onClick={() => {
              setSigningOut(true);
              void onSignOut().finally(() => {
                setSigningOut(false);
              });
            }}
            className={`mt-1 ${navControl} text-nav-foreground hover:bg-nav-raised hover:text-nav-active-foreground disabled:cursor-not-allowed disabled:opacity-60`}
          >
            {signingOut ? (
              <span
                aria-hidden="true"
                className="size-4 animate-spin rounded-full border-2 border-current border-t-transparent"
              />
            ) : (
              <Icon name="logOut" />
            )}
            Sign out
          </button>
        )}
      </div>
    </div>
  );
}

/**
 * Notices for the whole session: restricted mode (G8-47; until two active Super Admins with MFA exist,
 * only sign-in, own account and administrator management work) and a low number of recovery codes.
 */
function SessionNotices({ session }: { session: Session }) {
  const remaining = session.recovery_codes_remaining;
  const low = remaining !== undefined && remaining <= LOW_RECOVERY_CODES;
  if (!session.restricted_mode && !low) return null;
  return (
    <div className="space-y-3">
      {session.restricted_mode && (
        <Alert tone="warning" title="Restricted mode">
          The platform has fewer than two active Super Admins with an authenticator. Until a second
          one completes setup, only sign-in, your own account and administrator management are
          available.
        </Alert>
      )}
      {low && (
        <Alert
          tone="warning"
          title={
            remaining === 0
              ? 'You have no recovery codes left'
              : 'You are running out of recovery codes'
          }
          action={
            <Link to="/account" className="text-sm font-medium text-primary underline">
              Replace them
            </Link>
          }
        >
          {remaining === 0
            ? 'Without recovery codes, losing your authenticator locks you out until a Super Admin resets it.'
            : `Only ${String(remaining)} recovery ${remaining === 1 ? 'code is' : 'codes are'} left. Replace them on your account page.`}
        </Alert>
      )}
    </div>
  );
}
