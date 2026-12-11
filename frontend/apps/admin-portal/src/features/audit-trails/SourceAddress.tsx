import { Button, Dialog } from '@sms/ui';
import { useState } from 'react';
import { ReasonDialog } from '../step-up/ReasonDialog';

/** The record whose full source address an administrator asked to see. */
export type RevealTarget = {
  id: string;
  /** The masked prefix shown in the list, for example 203.0.113.0/24. */
  masked: string;
  /** What the record is, for the dialog ("the sign-in at 10 Dec 2026, 9:00 am PHT"). */
  description: string;
};

/**
 * One record's masked source address (IPv4 /24, IPv6 /48; G8-76) and, with the reveal permission, a
 * button that asks for the full address. Records without an address show a dash.
 */
export function SourceAddressCell({
  masked,
  canReveal,
  context,
  onReveal,
}: {
  masked: string | undefined;
  canReveal: boolean;
  /** Read by assistive technology after "Reveal full address", to tell the buttons apart. */
  context: string;
  onReveal: () => void;
}) {
  if (masked === undefined) {
    return (
      <span className="text-text-muted">
        <span aria-hidden="true">—</span>
        <span className="sr-only">No source address</span>
      </span>
    );
  }
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2 gap-y-1">
      <span className="font-mono text-xs break-all">{masked}</span>
      {canReveal && (
        <Button variant="secondary" size="sm" onClick={onReveal}>
          Reveal <span className="sr-only">full address of {context}</span>
        </Button>
      )}
    </span>
  );
}

/**
 * The reveal of one full source address (G8-76, TD-14): a justification of 10 to 500 characters and
 * a current authenticator code (fresh MFA), then the address in a dialog. The server records every
 * reveal before it answers. The address is held only while its dialog is open: closing it forgets the
 * address, and it is never put in the list, the page address or browser storage.
 */
export function RevealSourceAddress({
  target,
  onClose,
  reveal,
}: {
  target: RevealTarget | undefined;
  onClose: () => void;
  reveal: (id: string, justification: string) => Promise<string>;
}) {
  const [address, setAddress] = useState<string | undefined>(undefined);

  function close() {
    setAddress(undefined);
    onClose();
  }

  return (
    <>
      <ReasonDialog
        open={target !== undefined && address === undefined}
        onClose={close}
        title="Reveal full source address"
        description={
          <>
            The full address of {target?.description ?? 'this record'} (shown as{' '}
            <span className="font-mono">{target?.masked}</span>) is personal data. The reveal is
            recorded in the platform administration audit with your justification.
          </>
        }
        confirmLabel="Reveal address"
        reasonLabel="Justification"
        reasonHint="The investigation that needs the full address (10 to 500 characters)."
        reasonField="justification"
        run={async (justification) => {
          if (target === undefined) return;
          setAddress(await reveal(target.id, justification));
        }}
      />
      <Dialog
        open={target !== undefined && address !== undefined}
        onClose={close}
        title="Full source address"
        description="Recorded in the platform administration audit. It is not kept after you close this dialog."
        footer={<Button onClick={close}>Close</Button>}
      >
        <p className="font-mono text-base break-all" data-autofocus tabIndex={-1}>
          {address}
        </p>
      </Dialog>
    </>
  );
}
