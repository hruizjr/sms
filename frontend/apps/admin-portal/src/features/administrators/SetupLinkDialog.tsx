import { Alert, Button, CopyButton, Dialog } from '@sms/ui';
import { useState } from 'react';
import { setupLinkUrl, type SetupLink } from '../../lib/api/client';
import { formatDateTime } from '../../lib/format';

/**
 * A new setup link, shown once (G8-40, DG-9.5): the Super Admin copies it and gives it to the
 * administrator through a separate, trusted channel. The dialog closes only through "Done", after
 * which the link leaves the page.
 */
export function SetupLinkDialog({
  link,
  email,
  onDone,
}: {
  link: SetupLink | undefined;
  email: string;
  onDone: () => void;
}) {
  const [copiedOrStored, setCopiedOrStored] = useState(false);
  const url = link === undefined ? '' : setupLinkUrl(window.location.origin, link.token);
  return (
    <Dialog
      open={link !== undefined}
      onClose={() => undefined}
      dismissible={false}
      title="Setup link"
      description={`Give this link to ${email} through a trusted channel other than the one you use for their email address. It works once.`}
      footer={
        <Button
          disabled={!copiedOrStored}
          onClick={() => {
            setCopiedOrStored(false);
            onDone();
          }}
        >
          Done
        </Button>
      }
    >
      {link !== undefined && (
        <div className="space-y-4">
          <Alert tone="warning" title="Shown only now">
            The link is not shown again. If it is lost, reset the administrator’s credentials for a
            new one. It expires {formatDateTime(link.expires_at)}.
          </Alert>
          <div className="flex items-start gap-2 rounded-card border border-border bg-surface-subtle p-3">
            <code
              data-sensitive="setup-link"
              className="min-w-0 flex-1 font-mono text-sm break-all"
            >
              {url}
            </code>
            <CopyButton value={url} label="Copy setup link" />
          </div>
          <label className="flex items-start gap-2 text-sm">
            <input
              type="checkbox"
              checked={copiedOrStored}
              onChange={(e) => {
                setCopiedOrStored(e.target.checked);
              }}
              className="mt-0.5 size-4 accent-primary"
            />
            I copied the link and will give it to them safely.
          </label>
        </div>
      )}
    </Dialog>
  );
}
