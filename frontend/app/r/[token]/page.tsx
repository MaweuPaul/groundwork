import { ShieldAlert, ShieldCheck } from 'lucide-react';
import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import QRCode from 'qrcode';

import PrintButton from '@/components/features/parcels/report/print-button';
import ReportView from '@/components/features/parcels/report/report-view';
import { getPublicReport } from '@/lib/api';
import { formatUtc } from '@/lib/format';
import { siteOrigin } from '@/lib/origin';
import type { PublicReport } from '@/lib/types';

type Props = { params: Promise<{ token: string }> };

export const metadata: Metadata = {
  title: 'Shared parcel report · Groundwork',
  robots: { index: false, follow: false },
};

const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

function Verdict({ report }: { report: PublicReport }) {
  const { check } = report;
  const ok = check.intact && check.unchanged;
  const Icon = ok ? ShieldCheck : ShieldAlert;

  return (
    <div
      role="status"
      className={`flex items-start gap-3 rounded-md border p-4 text-body break-inside-avoid ${
        ok ? 'border-olive' : 'border-danger bg-danger-container'
      }`}
    >
      <Icon className={`mt-0.5 size-5 shrink-0 ${ok ? 'text-olive' : 'text-danger'}`} />
      <div className="flex flex-col gap-1">
        <p className="font-semibold">
          {ok
            ? `Verified: unchanged since it was shared on ${formatUtc(report.shared_at)}.`
            : !check.intact
              ? 'Warning: this parcel’s records failed their integrity check.'
              : 'Warning: the records this link was made with are no longer stored as they were.'}
        </p>
        <p className="text-label text-muted-foreground">
          {ok
            ? `Every one of the ${plural(report.records.length, 'record')} below was recomputed from its fingerprint when this page opened, ${formatUtc(check.checked_at)}.`
            : 'Don’t rely on this report. Ask the owner what changed, or check the audit export yourself as described below.'}
          {check.newer_records > 0 &&
            (check.newer_records === 1
              ? ' 1 record has been sealed since; it isn’t part of this report.'
              : ` ${check.newer_records} records have been sealed since; they aren’t part of this report.`)}
        </p>
      </div>
    </div>
  );
}

export default async function SharedReportPage({ params }: Props) {
  const { token } = await params;
  const report = await getPublicReport(token);

  if (!report.ok) {
    if (report.status === 404) notFound();
    if (report.status === 410) {
      return (
        <main className="mx-auto flex max-w-prose flex-col gap-2 p-6">
          <h1 className="text-h2 font-semibold">This link has been turned off</h1>
          <p className="text-body text-muted-foreground">
            The owner of this parcel turned off the link to its report. Ask them for a new one.
          </p>
        </main>
      );
    }
    if (report.status === 429) {
      return <main className="p-6 text-body">Too many requests. Try again in a minute.</main>;
    }
    throw new Error(report.error);
  }

  const url = `${await siteOrigin()}/r/${encodeURIComponent(token)}`;
  const qr = await QRCode.toString(url, { type: 'svg', margin: 0, errorCorrectionLevel: 'M' });
  const { data } = report;

  return (
    <ReportView
      parcel={data.parcel}
      records={data.records}
      headSeq={data.head_seq}
      headHash={data.head_hash}
      subtitle={
        <p className="text-label text-muted-foreground">
          Shared {formatUtc(data.shared_at)} · records #1–#{data.head_seq}
        </p>
      }
      actions={
        <div className="flex items-start gap-4">
          <div className="flex flex-col items-center gap-1">
            {/* Generated here from this page's own URL. */}
            <div className="size-24 [&>svg]:size-full" dangerouslySetInnerHTML={{ __html: qr }} />
            <span className="text-micro text-muted-foreground">Scan to recheck</span>
          </div>
          <PrintButton />
        </div>
      }
      notice={<Verdict report={data} />}
    />
  );
}
