import ParcelTrend, { type NdviPoint, type RainPoint } from '@/components/features/parcels/parcel-trend';
import BoundaryOutline from '@/components/features/parcels/report/boundary-outline';
import Border from '@/components/shared/border';
import FlagBadge from '@/components/shared/flag-badge';
import { formatArea, formatCoordinates } from '@/lib/format';
import { resultSummary, windowLabel } from '@/lib/methodologies';
import { findings } from '@/lib/report';
import type { PublicParcel, SnapshotSummary } from '@/lib/types';

const SCRIPT_URL = 'https://github.com/MaweuPaul/groundwork/blob/main/tools/verify_export.py';

const section = 'flex flex-col gap-4 p-5 break-inside-avoid print:border-0 print:p-0';

type Props = {
  parcel: PublicParcel;
  // Sealed records up to the chain head, in chain order.
  records: SnapshotSummary[];
  headSeq: number;
  headHash: string;
  subtitle?: React.ReactNode;
  actions?: React.ReactNode;
  notice?: React.ReactNode;
};

// The report itself, shared by the owner's page and the public link.
const ReportView = ({ parcel, records, headSeq, headHash, subtitle, actions, notice }: Props) => {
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

  return (
    <main className="mx-auto flex w-full max-w-5xl flex-col gap-6 p-6 print:max-w-none print:gap-8 print:p-0">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex flex-col gap-1">
          <p className="font-mono text-micro tracking-[0.08em] text-muted-foreground uppercase">
            Groundwork parcel report
          </p>
          <h1 className="text-display font-semibold tracking-tight">{parcel.name}</h1>
          <p className="text-label text-muted-foreground">
            {formatArea(parcel.area_ha)} ha · {parcel.region ? `${parcel.region} · ` : ''}
            {formatCoordinates(parcel.centroid_lat, parcel.centroid_lon)}
          </p>
          {subtitle}
        </div>
        {actions}
      </header>

      {notice}

      {parcel.description && <p className="max-w-prose text-body">{parcel.description}</p>}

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
          <BoundaryOutline geometry={parcel.geometry} />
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
          Chain head #{headSeq}: {headHash}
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
};

export default ReportView;
