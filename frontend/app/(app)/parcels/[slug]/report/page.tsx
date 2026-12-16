import type { Metadata } from 'next';
import { notFound, redirect } from 'next/navigation';

import PrintButton from '@/components/features/parcels/report/print-button';
import ReportView from '@/components/features/parcels/report/report-view';
import ShareLinks from '@/components/features/parcels/report/share-links';
import { getMe, getParcel, getParcelShares, getParcelSnapshots, verifyParcel } from '@/lib/api';
import { formatUtc } from '@/lib/format';
import { siteOrigin } from '@/lib/origin';
import { parcelPath, refFromSegment } from '@/lib/paths';

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const ref = refFromSegment((await params).slug);
  const parcel = ref ? await getParcel(ref) : null;
  return { title: parcel?.ok ? `${parcel.data.name} report · Groundwork` : 'Report · Groundwork' };
}

export default async function ReportPage({ params }: Props) {
  const { slug } = await params;
  const ref = refFromSegment(slug);
  if (!ref) notFound();

  const parcel = await getParcel(ref);
  if (!parcel.ok) {
    if (parcel.status === 404) notFound();
    throw new Error(parcel.error);
  }

  const reportPath = `${parcelPath(parcel.data)}/report`;
  if (`/parcels/${decodeURIComponent(slug)}/report` !== reportPath) redirect(reportPath);

  // Checked before loading, so a record sealed in between is left out instead of
  // appearing above a head that doesn't cover it.
  const check = await verifyParcel(ref);
  if (!check.ok) throw new Error(check.error);
  const me = await getMe();
  const owner = me.ok && me.data.id === parcel.data.owner_id;
  const [snapshots, shares] = await Promise.all([getParcelSnapshots(ref), owner ? getParcelShares(ref) : null]);
  if (!snapshots.ok) throw new Error(snapshots.error);
  if (shares && !shares.ok) throw new Error(shares.error);

  if (!check.data.intact) {
    return (
      <main className="p-6 text-body">
        These records failed their integrity check, so no report can be made. The chain check on the parcel page lists
        the problems.
      </main>
    );
  }

  const head = check.data.head_seq ?? 0;
  const records = snapshots.data
    .filter((s) => s.status === 'completed' && (s.parcel_seq ?? Infinity) <= head)
    .sort((a, b) => (a.parcel_seq ?? 0) - (b.parcel_seq ?? 0));

  if (records.length !== check.data.records) throw new Error('The report is missing sealed records.');
  if (records.length === 0 || !check.data.head_hash) {
    return <main className="p-6 text-body">Nothing to report yet. Run a snapshot first.</main>;
  }

  const region = typeof parcel.data.metadata.region === 'string' ? parcel.data.metadata.region : null;

  return (
    <ReportView
      parcel={{ ...parcel.data, region }}
      records={records}
      headSeq={head}
      headHash={check.data.head_hash}
      subtitle={
        <p className="text-label text-muted-foreground">
          {records.length} sealed {records.length === 1 ? 'record' : 'records'}, all verified{' '}
          {formatUtc(check.data.checked_at)}
        </p>
      }
      actions={<PrintButton />}
      notice={
        shares && (
          <ShareLinks
            parcelId={parcel.data.id}
            reportPath={reportPath}
            origin={await siteOrigin()}
            shares={shares.data}
          />
        )
      }
    />
  );
}
