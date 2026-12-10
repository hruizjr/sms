import { Alert, Button, Card, DescriptionItem, DescriptionList, PageHeader } from '@sms/ui';
import { useEffect, useState } from 'react';
import { ENVIRONMENT_LABELS, ROLE_LABELS, formatDateTime } from '../../lib/format';
import { useSession, useSignedInSession } from '../auth/session';
import { ChangePasswordDialog } from './ChangePasswordDialog';
import { OwnSessions } from './OwnSessions';
import { RecoveryCodesCard } from './RecoveryCodesCard';

const MFA_METHODS: Record<string, string> = {
  totp: 'Authenticator code',
  recovery_code: 'Recovery code',
};

/**
 * The administrator's own account (G8-29, G8-39; DG-9.4): who they are, their recovery codes, their
 * password and their sessions. Every administrator has this page, whatever their role.
 */
export function AccountPage() {
  const session = useSignedInSession();
  const [passwordOpen, setPasswordOpen] = useState(false);
  const [passwordChanged, setPasswordChanged] = useState(false);
  const [sessionsVersion, setSessionsVersion] = useState(0);

  useEffect(() => {
    document.title = 'Admin · Your account';
  }, []);

  return (
    <div className="space-y-6">
      <PageHeader
        title="Your account"
        description="Your sign-in details, recovery codes and sessions."
      />
      <Card heading="Profile">
        <DescriptionList>
          <DescriptionItem term="Email address">
            <span className="break-words">{session.email}</span>
          </DescriptionItem>
          <DescriptionItem term="Role">{ROLE_LABELS[session.role]}</DescriptionItem>
          <DescriptionItem term="Environment">
            {ENVIRONMENT_LABELS[session.environment]}
          </DescriptionItem>
          <DescriptionItem term="Signed in with">
            {session.mfa_method !== undefined
              ? (MFA_METHODS[session.mfa_method] ?? session.mfa_method)
              : '—'}
          </DescriptionItem>
          <DescriptionItem term="This session ends">
            {formatDateTime(session.expires_at)} at the latest
          </DescriptionItem>
        </DescriptionList>
      </Card>

      <RecoveryCodesCard />

      <Card
        heading="Password"
        description="Changing your password signs out your other sessions. It needs your current password and a current authenticator code."
        actions={
          <Button
            variant="secondary"
            size="sm"
            onClick={() => {
              setPasswordChanged(false);
              setPasswordOpen(true);
            }}
          >
            Change password
          </Button>
        }
      >
        {passwordChanged ? (
          <Alert tone="success" title="Your password was changed">
            Your other sessions were signed out.
          </Alert>
        ) : (
          <p className="text-sm text-text-muted">Use a long password that you use nowhere else.</p>
        )}
      </Card>
      <ChangePasswordDialog
        open={passwordOpen}
        onClose={() => {
          setPasswordOpen(false);
        }}
        onChanged={() => {
          setPasswordOpen(false);
          setPasswordChanged(true);
          setSessionsVersion((n) => n + 1);
        }}
      />

      <OwnSessions version={sessionsVersion} />
      <SignOutHint />
    </div>
  );
}

function SignOutHint() {
  const { signOut } = useSession();
  return (
    <p className="text-sm text-text-muted">
      To end this session, use{' '}
      <button
        type="button"
        onClick={() => void signOut()}
        className="font-medium text-primary underline"
      >
        Sign out
      </button>
      .
    </p>
  );
}
