'use client';

import { Link2, Plus } from 'lucide-react';
import { useState, useTransition } from 'react';

import { createShareAction, revokeShareAction } from '@/app/(app)/parcels/[slug]/report/actions';
import Border from '@/components/shared/border';
import CopyButton from '@/components/shared/copy-button';
import { Button } from '@/components/ui/button';
import { formatUtc } from '@/lib/format';
import type { ReportShare } from '@/lib/types';

type Props = {
  parcelId: string;
  reportPath: string;
  origin: string;
  shares: ReportShare[];
};

// The owner's public links to this report. Each is pinned to the records sealed when it was
// made; anyone with the link can open it without signing in until it's turned off.
const ShareLinks = ({ parcelId, reportPath, origin, shares }: Props) => {
  const [error, setError] = useState<string | null>(null);
  const [pending, startTransition] = useTransition();
  const active = shares.filter((s) => !s.revoked_at);

  const run = (action: () => Promise<{ ok: true } | { ok: false; error: string }>) =>
    startTransition(async () => {
      const result = await action();
      setError(result.ok ? null : result.error);
    });

  const revoke = (share: ReportShare) => {
    if (!window.confirm('Turn this link off? Anyone who has it will see that it was turned off.')) return;
    run(() => revokeShareAction(parcelId, share.id, reportPath));
  };

  return (
    <Border className="flex flex-col gap-4 p-5 print:hidden">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex flex-col gap-1">
          <h2 className="flex items-center gap-2 text-h2 font-semibold">
            <Link2 className="size-5" />
            Share with a lender
          </h2>
          <p className="max-w-prose text-label text-muted-foreground">
            A link shows this report, as it is now, to anyone who has it, without signing in. Each time it&apos;s
            opened it rechecks the records and says whether anything has changed. Records sealed later aren&apos;t
            added. You can turn a link off at any time.
          </p>
        </div>
        <Button variant="outline" size="lg" onClick={() => run(() => createShareAction(parcelId, reportPath))} disabled={pending}>
          <Plus />
          {pending ? 'Working…' : 'Create link'}
        </Button>
      </div>

      {error && <p className="text-label text-danger">{error}</p>}

      {active.length > 0 && (
        <ul className="flex flex-col gap-2">
          {active.map((s) => {
            const url = `${origin}/r/${s.token}`;
            return (
              <li key={s.id} className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-sm bg-surface-container px-3 py-2">
                <span className="flex min-w-0 items-center gap-2 font-mono text-micro">
                  <span className="truncate">{url}</span>
                  <CopyButton value={url} label="Copy link" />
                </span>
                <span className="text-label text-muted-foreground">
                  Records #1–#{s.head_seq} · made {formatUtc(s.created_at)}
                </span>
                <Button variant="ghost" size="sm" className="ml-auto" onClick={() => revoke(s)} disabled={pending}>
                  Turn off
                </Button>
              </li>
            );
          })}
        </ul>
      )}
    </Border>
  );
};

export default ShareLinks;
