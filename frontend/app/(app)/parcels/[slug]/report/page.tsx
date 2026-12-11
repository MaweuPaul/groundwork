import type { Metadata } from 'next';
import { notFound, redirect } from 'next/navigation';

import ParcelTrend, { type NdviPoint, type RainPoint } from '@/components/features/parcels/parcel-trend';
import BoundaryOutline from '@/components/features/parcels/report/boundary-outline';
import PrintButton from '@/components/features/parcels/report/print-button';
import Border from '@/components/shared/border';
import FlagBadge from '@/components/shared/flag-badge';
import { getParcel, getParcelSnapshots, verifyParcel } from '@/lib/api';
import { formatArea, formatCoordinates, formatUtc } from '@/lib/format';
import { resultSummary, windowLabel } from '@/lib/methodologies';
import { parcelPath, refFromSegment } from '@/lib/paths';
import { findings } from '@/lib/report';

type Props = { params: Promise<{ slug: string }> };

const SCRIPT_URL = 'https://github.com/MaweuPaul/groundwork/blob/main/tools/verify_export.py';

const section = 'flex flex-col gap-4 p-5 break-inside-avoid print:border-0 print:p-0';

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

  const canonical = `${parcelPath(parcel.data)}/report`;
  if (`/parcels/${decodeURIComponent(slug)}/report` !== canonical) redirect(canonical);

  // Checked before loading, so a record sealed in between is left out instead of
  // appearing above a head that doesn't cover it.
  const check = await verifyParcel(ref);
  if (!check.ok) throw new Error(check.error);
  const snapshots = await getParcelSnapshots(ref);
  if (!snapshots.ok) throw new Error(snapshots.error);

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
  if (records.length === 0) {
    return <main className="p-6 text-body">Nothing to report yet. Run a snapshot first.</main>;
  }

  const trend: NdviPoint[] = records
    .filter((s) => s.methodology === 'ndvi-s2-median' && s.measurements.ndvi_mean !== undefined)
    .map((s) => ({
      id: s.id,
      dateStart: s.date_start,
      dateEnd: s.date_end,
      ndvi: s.measurements.ndvi_mean,
      validPixelPct: s.measurements.valid_pixel_pct,
    }))
    .sort((a, b) => a.dateEnd.localeCompare(b.dateEnd));

  const rain: RainPoint[] = records
    .filter((s) => s.measurements.rain_pct_of_normal !== undefined)
    .map((s) => ({
      id: s.id,
      dateStart: s.date_start,
      dateEnd: s.date_end,
      pctOfNormal: s.measurements.rain_pct_of_normal,
      totalMm: s.measurements.rain_total_mm,
      normalMm: s.measurements.rain_normal_mm,
    }))
    .sort((a, b) => a.dateEnd.localeCompare(b.dateEnd));

  const region = typeof parcel.data.metadata.region === 'string' ? parcel.data.metadata.region : null;

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-col gap-6 p-6 print:max-w-none print:gap-8 print:p-0">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          <p className="font-mono text-micro tracking-[0.08em] text-muted-foreground uppercase">
            Groundwork parcel report
          </p>
          <h1 className="text-display font-semibold tracking-tight">{parcel.data.name}</h1>
          <p className="text-label text-muted-foreground">
            {formatArea(parcel.data.area_ha)} ha · {region ? `${region} · ` : ''}
            {formatCoordinates(parcel.data.centroid_lat, parcel.data.centroid_lon)} · Parcel {parcel.data.short_id}
          </p>
          <p className="text-label text-muted-foreground">
            {records.length} sealed {records.length === 1 ? 'record' : 'records'}, all verified{' '}
            {formatUtc(check.data.checked_at)}
          </p>
        </div>
        <PrintButton />
      </header>

      {parcel.data.description && <p className="max-w-prose text-body">{parcel.data.description}</p>}

      <Border className={section}>
        <h2 className="text-h2 font-semibold">Findings</h2>
        <div className="flex flex-col gap-5">
          {findings(records).map((f) => (
            <div key={f.methodology} className="flex flex-col gap-1.5">
              <h3 className="text-label font-semibold">{f.title}</h3>
              {f.sentences.map((s) => (
                <p key={s} className="max-w-prose text-body">
                  {s}
                </p>
              ))}
              {f.warnings.map((w) => (
                <p key={`${w.seq}-${w.flag.flag}`} className="flex flex-wrap items-center gap-2 text-label">
                  <FlagBadge flag={w.flag} />
                  <span>
                    Record #{w.seq}
                    {w.flag.detail ? `: ${w.flag.detail}` : ''}
                  </span>
                </p>
              ))}
            </div>
          ))}
        </div>
      </Border>

      <div className="grid gap-6 lg:grid-cols-2 print:grid-cols-2">
        <Border className={section}>
          <div>
            <h2 className="text-h2 font-semibold">Boundary</h2>
            <p className="text-label text-muted-foreground">As registered by the owner. Every record was measured on it.</p>
          </div>
          <BoundaryOutline geometry={parcel.data.geometry} />
        </Border>

        {(trend.length > 0 || rain.length > 0) && (
          <Border className={section}>
            <div>
              <h2 className="text-h2 font-semibold">Vegetation &amp; rainfall</h2>
              <p className="text-label text-muted-foreground">From the sealed records only.</p>
            </div>
            <ParcelTrend ndvi={trend} rain={rain} />
          </Border>
        )}
      </div>

      <Border className="flex flex-col gap-4 p-5 print:border-0 print:p-0">
        <div>
          <h2 className="text-h2 font-semibold">Evidence</h2>
          <p className="text-label text-muted-foreground">
            Every sealed record of this parcel, in the order it was sealed. Each fingerprint is the SHA-256 of the
            record&apos;s text, which includes the fingerprint before it.
          </p>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-label">
            <thead>
              <tr className="border-b">
                <th className="py-2 pr-4">#</th>
                <th className="py-2 pr-4">Method</th>
                <th className="py-2 pr-4">Period</th>
                <th className="py-2 pr-4">Result</th>
                <th className="py-2">Fingerprint</th>
              </tr>
            </thead>
            <tbody>
              {records.map((s) => (
                <tr key={s.id} className="break-inside-avoid border-b align-top">
                  <td className="py-2 pr-4">{s.parcel_seq}</td>
                  <td className="py-2 pr-4">
                    {s.methodology} {s.methodology_version}
                  </td>
                  <td className="py-2 pr-4 whitespace-nowrap">{windowLabel(s.methodology, s.date_start, s.date_end)}</td>
                  <td className="py-2 pr-4">
                    <div className="flex flex-col items-start gap-1">
                      {resultSummary(s.methodology, s.measurements) ?? '—'}
                      {s.flags.map((f) => (
                        <FlagBadge key={f.flag} flag={f} />
                      ))}
                    </div>
                  </td>
                  <td className="py-2 font-mono text-micro break-all">{s.record_hash}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="font-mono text-micro break-all">
          Chain head #{head}: {check.data.head_hash}
        </p>
      </Border>

      <Border className={section}>
        <h2 className="text-h2 font-semibold">How to check this report</h2>
        <ol className="flex max-w-prose list-decimal flex-col gap-2 pl-5 text-body">
          <li>Ask the owner for the parcel&apos;s audit export, a single file they download from the parcel page.</li>
          <li>
            Run Groundwork&apos;s free checker on it: <span className="font-mono text-label">verify_export.py</span>,
            from <span className="break-all">{SCRIPT_URL}</span>. It needs only Python and runs on your own computer,
            without Groundwork.
          </li>
          <li>
            Check that it ends with <span className="font-mono text-label">RESULT: intact</span> and reports the chain
            head above. Keep that head fingerprint: run the checker later with{' '}
            <span className="font-mono text-label">--kept</span> and the fingerprint, and it confirms every record in
            this report is still there, unchanged.
          </li>
        </ol>
      </Border>

      <Border className={section}>
        <h2 className="text-h2 font-semibold">What this doesn&apos;t prove</h2>
        <ul className="flex max-w-prose list-disc flex-col gap-2 pl-5 text-body">
          <li>Who owns or occupies the land. The boundary is the one the owner drew; it is not a title or a survey.</li>
          <li>
            That the measurements are right on the ground. They are read from satellites and public datasets: rainfall
            describes an area of about 5.5 km around the parcel, and soil values are predictions, not a test of this
            field. The fingerprints prove the records haven&apos;t changed since they were sealed, not that the data
            they were read from was correct.
          </li>
          <li>
            What happened outside the periods listed. The owner chose which periods to measure; the report shows every
            record they sealed, not every season.
          </li>
        </ul>
      </Border>
    </main>
  );
}
