import { Icon } from '@sms/ui';

/**
 * The admin application's name with its mark (DG-9.3). The violet admin tokens and this name keep it
 * visibly apart from the client portal. "inverse" is for the dark navigation surface.
 */
export function BrandMark({ tone = 'default' }: { tone?: 'default' | 'inverse' }) {
  return (
    <p
      className={`flex items-center gap-2.5 text-sm font-semibold tracking-tight ${
        tone === 'inverse' ? 'text-nav-active-foreground' : 'text-text'
      }`}
    >
      <span
        aria-hidden="true"
        className="flex size-7 items-center justify-center rounded-control bg-primary text-primary-foreground"
      >
        <Icon name="shield" className="size-4" />
      </span>
      Platform administration
    </p>
  );
}
