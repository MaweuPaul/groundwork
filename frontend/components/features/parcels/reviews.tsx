'use client';

import { useActionState } from 'react';
import Border from '@/components/shared/border';
import { Button } from '@/components/ui/button';
import { formatUtc } from '@/lib/format';

type Verdict = { auditor: string; mine: boolean; decision: string; reason: string; decided_at: string };
export type Reviews = {
  auditors: string[] | null;
  claims: {
    id: string;
    statement: string;
    head_seq: number;
    head_hash: string;
    created_at: string;
    verdicts: Verdict[];
  }[];
};
const field = 'min-w-0 rounded-md border bg-background px-3 py-2 text-body';
export default function ReviewPanel({
  reviews,
  save,
}: {
  reviews: Reviews;
  save: (previous: string, form: FormData) => Promise<string>;
}) {
  const [error, action, pending] = useActionState(save, '');
  return (
    <Border className="flex flex-col gap-4 p-6">
      <h2 className="text-lg font-semibold">Independent review</h2>
      {reviews.auditors ? (
        <>
          <p className="text-body text-muted-foreground">
            Auditors can read this parcel, download its records and review claims. Access includes future snapshots.
          </p>
          <form action={action} className="flex flex-wrap gap-2">
            <input
              required
              name="username"
              aria-label="Auditor username"
              placeholder="Auditor username"
              className={field}
            />
            <Button disabled={pending} name="operation" value="grant">
              Grant access
            </Button>
          </form>
          {reviews.auditors.map((name) => (
            <form key={name} action={action} className="flex items-center gap-3">
              <span>@{name}</span>
              <input type="hidden" name="username" value={name} />
              <Button variant="outline" disabled={pending} name="operation" value="revoke">
                Revoke access
              </Button>
            </form>
          ))}
          <form action={action} className="flex flex-col items-start gap-2 border-t pt-4">
            <label htmlFor="statement">Claim about the sealed records</label>
            <textarea id="statement" required maxLength={2000} name="statement" className={field + ' w-full'} />
            <Button disabled={pending} name="operation" value="claim">
              Submit claim at current chain head
            </Button>
          </form>
        </>
      ) : (
        <p>Read-only parcel access. Review the records through each claim&apos;s chain position before giving a verdict.</p>
      )}
      {error && (
        <p role="alert" className="text-destructive">
          {error}
        </p>
      )}
      {!reviews.claims.length && <p className="text-muted-foreground">No claims submitted.</p>}
      {reviews.claims.map((c) => (
        <article key={c.id} className="space-y-3 border-t pt-4 break-words">
          <p className="font-medium whitespace-pre-wrap">{c.statement}</p>
          <p className="text-caption text-muted-foreground">
            {formatUtc(c.created_at)} / Through record #{c.head_seq} <code className="break-all">{c.head_hash}</code>
          </p>
          {c.verdicts.map((v) => (
            <div key={v.auditor} className="rounded-md bg-surface-container p-3">
              <strong>
                @{v.auditor} / {v.decision}
              </strong>{' '}
              / {formatUtc(v.decided_at)}
              <p className="whitespace-pre-wrap">{v.reason}</p>
            </div>
          ))}
          {!reviews.auditors && !c.verdicts.some((v) => v.mine) && (
            <form action={action} className="flex flex-wrap items-center gap-2">
              <input type="hidden" name="claim" value={c.id} />
              <select required name="decision" aria-label="Verdict" className={field} defaultValue="">
                <option disabled value="">
                  Choose verdict
                </option>
                <option value="supported">Supported</option>
                <option value="unsupported">Unsupported</option>
                <option value="inconclusive">Inconclusive</option>
              </select>
              <input
                className={field + ' flex-1'}
                required
                maxLength={2000}
                name="reason"
                aria-label="Reason"
                placeholder="Explain your verdict"
              />
              <Button disabled={pending} name="operation" value="verdict">
                Submit final verdict
              </Button>
            </form>
          )}
        </article>
      ))}
    </Border>
  );
}
