import { methodologyView } from '@/lib/methodologies';
import type { SnapshotFlag, SnapshotSummary } from '@/lib/types';

export type Finding = {
  methodology: string;
  title: string;
  sentences: string[];
  warnings: { seq: number; flag: SnapshotFlag }[];
};

const pct = (v: number) => `${v.toFixed(0)}%`;
const signed = (v: number, digits: number) => `${v >= 0 ? '+' : '−'}${Math.abs(v).toFixed(digits)}`;
const period = (s: SnapshotSummary) => `${s.date_start} to ${s.date_end}`;
const cite = (s: SnapshotSummary) => ` (record #${s.parcel_seq})`;

// One sentence from a record's measurements, or undefined if the expected ones are missing.
const sentences: Record<string, (m: Record<string, number>, s: SnapshotSummary) => string | undefined> = {
  'ndvi-s2-median': (m, s) =>
    m.ndvi_mean === undefined
      ? undefined
      : `Mean vegetation index (NDVI) was ${m.ndvi_mean.toFixed(3)} for ${period(s)}` +
        (m.valid_pixel_pct === undefined ? '' : `, with ${pct(m.valid_pixel_pct)} of the parcel clear of cloud`),
  'chirps-rain-season': (m, s) =>
    m.rain_total_mm === undefined
      ? undefined
      : `Rainfall around the parcel totalled ${Math.round(m.rain_total_mm)} mm for ${period(s)}` +
        (m.rain_pct_of_normal === undefined || m.rain_normal_mm === undefined
          ? ''
          : `, ${pct(m.rain_pct_of_normal)} of the 1991–2020 normal of ${Math.round(m.rain_normal_mm)} mm`) +
        (m.longest_dry_spell_days === undefined ? '' : `; the longest dry spell was ${Math.round(m.longest_dry_spell_days)} days`),
  'ndvi-anomaly-s2': (m, s) =>
    m.ndvi_anomaly === undefined
      ? undefined
      : `Vegetation for ${period(s)} was ${signed(m.ndvi_anomaly, 3)} NDVI ${m.ndvi_anomaly >= 0 ? 'above' : 'below'} the same dates in ` +
        (m.ndvi_baseline_years === undefined ? 'earlier years' : `${m.ndvi_baseline_years} earlier years`),
  'land-profile': (m) =>
    m.soil_ph === undefined
      ? undefined
      : `Predicted topsoil pH is ${m.soil_ph.toFixed(1)}` +
        (m.slope_steep_pct === undefined ? '' : ` and ${pct(m.slope_steep_pct)} of the ground is steep`) +
        (m.elevation_m === undefined ? '' : `, at about ${Math.round(m.elevation_m)} m above sea level`),
  'water-history-jrc': (m) =>
    m.water_ever_pct === undefined
      ? undefined
      : `${pct(m.water_ever_pct)} of the parcel was seen under water at least once between 1984 and 2021` +
        (m.water_permanent_pct === undefined ? '' : `, and ${pct(m.water_permanent_pct)} is permanent water`),
  'flood-s1': (m, s) =>
    m.flood_peak_pct === undefined
      ? undefined
      : `At its peak, ${m.flood_peak_pct.toFixed(1)}% of the parcel was flooded during ${period(s)}` +
        (m.flood_peak_anomaly_pct === undefined
          ? ''
          : `, ${Math.abs(m.flood_peak_anomaly_pct).toFixed(1)} percentage points ${m.flood_peak_anomaly_pct >= 0 ? 'above' : 'below'} the usual peak for those dates`),
  'landcover-dynamic-world': (m, s) => {
    const parts = (
      [
        ['crops', m.crops_pct],
        ['trees', m.trees_pct],
        ['grass and shrub', m.grass_shrub_pct],
        ['built up', m.built_pct],
        ['water', m.water_pct],
        ['bare ground', m.bare_pct],
      ] as const
    ).filter(([, v]) => v !== undefined && v >= 1);
    return parts.length === 0
      ? undefined
      : `For ${period(s)}, the land was ${parts.map(([name, v]) => `${pct(v!)} ${name}`).join(', ')}`;
  },
};

// The measurement compared across windows when a methodology has several records.
const headline: Record<string, [slug: string, describe: (lo: number, hi: number) => string]> = {
  'ndvi-s2-median': ['ndvi_mean', (lo, hi) => `mean NDVI ranged from ${lo.toFixed(3)} to ${hi.toFixed(3)}`],
  'chirps-rain-season': ['rain_pct_of_normal', (lo, hi) => `rainfall ranged from ${pct(lo)} to ${pct(hi)} of normal`],
  'ndvi-anomaly-s2': ['ndvi_anomaly', (lo, hi) => `vegetation against earlier years ranged from ${signed(lo, 3)} to ${signed(hi, 3)} NDVI`],
  'flood-s1': ['flood_peak_pct', (lo, hi) => `the peak flooded share ranged from ${lo.toFixed(1)}% to ${hi.toFixed(1)}%`],
  'landcover-dynamic-world': ['crops_pct', (lo, hi) => `cropland ranged from ${pct(lo)} to ${pct(hi)} of the parcel`],
};

const byPeriod = (a: SnapshotSummary, b: SnapshotSummary) =>
  a.date_end.localeCompare(b.date_end) || (a.parcel_seq ?? 0) - (b.parcel_seq ?? 0);

// Plain sentences per methodology: the latest record, and the range when there are several.
export function findings(records: SnapshotSummary[]): Finding[] {
  const groups = new Map<string, SnapshotSummary[]>();
  for (const r of records) groups.set(r.methodology, [...(groups.get(r.methodology) ?? []), r]);

  return [...groups.entries()].map(([slug, group]) => {
    const sorted = [...group].sort(byPeriod);
    const latest = sorted[sorted.length - 1];
    const out: string[] = [];

    const sentence = sentences[slug]?.(latest.measurements, latest);
    out.push(
      sentence
        ? `${sentence}${cite(latest)}.`
        : `Recorded with ${slug} ${latest.methodology_version} for ${period(latest)}${cite(latest)}; see the evidence table.`,
    );

    const h = headline[slug];
    const values = h ? sorted.map((r) => r.measurements[h[0]]).filter((v) => v !== undefined) : [];
    if (h && values.length > 1) {
      out.push(
        `Across ${values.length} windows from ${sorted[0].date_start} to ${latest.date_end}, ${h[1](Math.min(...values), Math.max(...values))}.`,
      );
    }

    return {
      methodology: slug,
      title: methodologyView(slug)?.title ?? slug,
      sentences: out,
      warnings: sorted.flatMap((r) => r.flags.map((flag) => ({ seq: r.parcel_seq ?? 0, flag }))),
    };
  });
}
