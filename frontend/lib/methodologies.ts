import { CalendarDays, CloudRain, Database, History, type LucideIcon, Mountain, Satellite, Sprout, Trees, Umbrella, Waves } from 'lucide-react';

// How each methodology's results are shown. Names, units and descriptions of measurements come
// from the API; this only adds what the database doesn't say: which result headlines a row,
// and the context lines on the snapshot page.
type MethodologyView = {
  title: string;
  icon: LucideIcon;
  scale: string;
  // Help for the date range in the snapshot dialog.
  windowHelp: string;
  // Takes no dates: the snapshot's date is the day it was read. Mirrors the methodology's
  // windowless flag, which snapshot responses don't carry.
  windowless?: boolean;
  // Measurement order on the snapshot page; ones not listed follow.
  order: string[];
  summary: (m: Record<string, number>) => string | undefined;
  inputs: [label: string, value: string][];
  formula: string;
  sources: SourcesView;
};

// How the sources a snapshot was computed from are listed.
export type SourcesView = {
  title: string;
  icon: LucideIcon;
  count: (n: number) => string;
  // One reading per UTC day: list the day, without a time or cloud cover.
  daily: boolean;
  note?: string;
};

const views: Record<string, MethodologyView> = {
  'ndvi-s2-median': {
    title: 'Vegetation measurements',
    icon: Sprout,
    scale: '10 m pixels · median composite',
    windowHelp:
      'The dates of imagery to use. Every clear Sentinel-2 view of the parcel in this range is combined into one median picture, so short gaps in coverage don’t matter.',
    order: ['ndvi_mean', 'ndvi_max', 'valid_pixel_pct'],
    summary: (m) =>
      m.ndvi_mean === undefined
        ? undefined
        : `NDVI ${m.ndvi_mean.toFixed(3)}` +
          (m.valid_pixel_pct === undefined ? '' : ` · ${m.valid_pixel_pct.toFixed(0)}% clear`),
    inputs: [
      ['Sensor', 'Sentinel-2, Level-2A surface reflectance'],
      ['Bands', 'B4 (red), B8 (near-infrared)'],
      ['Composite', 'median of every clear view in the window'],
      ['Resolution', '10 m'],
    ],
    formula: 'NDVI = (B8 − B4) / (B8 + B4)',
    sources: {
      title: 'Imagery sources',
      icon: Satellite,
      count: (n) => `${n} ${n === 1 ? 'scene' : 'scenes'} in the composite`,
      daily: false,
      note: 'Copernicus Sentinel-2 Level-2A surface reflectance via Google Earth Engine. Scene cloud is the whole tile’s estimate; clouds over the parcel were masked per pixel with Cloud Score+.',
    },
  },
  'chirps-rain-season': {
    title: 'Rainfall measurements',
    icon: CloudRain,
    scale: '~5.5 km pixels · 1991–2020 normal',
    windowHelp:
      'The days to total, start and end included. Each day’s rainfall is summed and compared with the same dates in 1991–2020. CHIRPS is published a few weeks after each month ends, so very recent days aren’t available yet.',
    order: ['rain_total_mm', 'rain_normal_mm', 'rain_pct_of_normal', 'rainy_days', 'longest_dry_spell_days'],
    summary: (m) =>
      m.rain_total_mm === undefined
        ? undefined
        : `${Math.round(m.rain_total_mm)} mm` +
          (m.rain_pct_of_normal === undefined ? '' : ` · ${m.rain_pct_of_normal.toFixed(0)}% of normal`),
    inputs: [
      ['Dataset', 'CHIRPS daily rainfall, UCSB Climate Hazards Center'],
      ['Normal', 'Same calendar window, 1991–2020'],
      ['Resolution', '~5.5 km (0.05°); values describe the area around the parcel'],
    ],
    formula: '% of normal = window total ÷ mean of the same window in 1991–2020 × 100',
    sources: {
      title: 'Rainfall data',
      icon: CalendarDays,
      count: (n) => `${n} daily ${n === 1 ? 'reading' : 'readings'}`,
      daily: true,
      note: 'CHIRPS daily rainfall from the UCSB Climate Hazards Center, via Google Earth Engine. Each day’s grid was averaged over the parcel; the version is the one Earth Engine reported when it was read.',
    },
  },
  'ndvi-anomaly-s2': {
    title: 'Vegetation against earlier years',
    icon: History,
    scale: '10 m pixels · up to 5 earlier years',
    windowHelp:
      'The dates to compare. The same dates in up to five earlier years (from 2019) form the baseline; a year counts only if enough of the parcel was clear. Longer windows give more years a chance to count.',
    order: ['ndvi_anomaly', 'ndvi_mean', 'ndvi_baseline_mean', 'ndvi_baseline_years', 'valid_pixel_pct'],
    summary: (m) =>
      m.ndvi_anomaly === undefined
        ? undefined
        : `NDVI ${m.ndvi_anomaly >= 0 ? '+' : '−'}${Math.abs(m.ndvi_anomaly).toFixed(3)}` +
          (m.ndvi_baseline_years === undefined ? ' vs earlier years' : ` vs ${m.ndvi_baseline_years}-year baseline`),
    inputs: [
      ['Sensor', 'Sentinel-2, Level-2A surface reflectance'],
      ['Composite', 'median of every clear view, as in the NDVI methodology'],
      ['Baseline', 'same calendar window, up to 5 earlier years from 2019, at least 3 counted'],
      ['Resolution', '10 m'],
    ],
    formula: 'anomaly = window NDVI − mean NDVI of the counted earlier years',
    sources: {
      title: 'Imagery sources',
      icon: Satellite,
      count: (n) => `${n} ${n === 1 ? 'scene' : 'scenes'} across the window and baseline years`,
      daily: false,
      note: 'Copernicus Sentinel-2 Level-2A surface reflectance via Google Earth Engine, for the window and each baseline year. Clouds were masked per pixel with Cloud Score+.',
    },
  },
  'land-profile': {
    title: 'Soil and terrain',
    icon: Mountain,
    scale: '30 m pixels · averaged over the parcel',
    windowHelp: 'Soil and terrain describe the land, not a season, so there are no dates to choose.',
    windowless: true,
    order: [
      'soil_ph',
      'soil_organic_carbon',
      'soil_nitrogen',
      'soil_clay_pct',
      'bedrock_depth_cm',
      'elevation_m',
      'slope_mean_deg',
      'slope_steep_pct',
    ],
    summary: (m) =>
      m.soil_ph === undefined
        ? undefined
        : `pH ${m.soil_ph.toFixed(1)}` +
          (m.slope_steep_pct === undefined ? '' : ` · ${m.slope_steep_pct.toFixed(0)}% steep`),
    inputs: [
      ['Soil', 'iSDAsoil v1, 30 m predictions for Africa, topsoil 0–20 cm'],
      ['Terrain', 'Copernicus DEM GLO-30'],
      ['Resolution', '30 m'],
    ],
    formula: 'each value = mean over the parcel’s pixels; steep ground = share of pixels above the steep slope setting',
    sources: {
      title: 'Datasets read',
      icon: Database,
      count: (n) => `${n} ${n === 1 ? 'dataset' : 'datasets and tiles'}`,
      daily: false,
      note: 'iSDAsoil predictions are made from field samples taken 2001–2017, so they describe the area’s soil, not a test of this field. Each dataset is listed with the version Earth Engine reported when it was read.',
    },
  },
  'water-history-jrc': {
    title: 'Water history',
    icon: Waves,
    scale: '30 m pixels · Landsat 1984–2021',
    windowHelp: 'Water history covers every Landsat view from 1984 to 2021, so there are no dates to choose.',
    windowless: true,
    order: [
      'water_ever_pct',
      'water_frequent_pct',
      'water_seasonal_pct',
      'water_permanent_pct',
      'water_occurrence_mean_pct',
    ],
    summary: (m) =>
      m.water_ever_pct === undefined
        ? undefined
        : `${m.water_ever_pct.toFixed(0)}% ever under water` +
          (m.water_permanent_pct === undefined ? '' : ` · ${m.water_permanent_pct.toFixed(0)}% permanent`),
    inputs: [
      ['Dataset', 'JRC Global Surface Water v1.4, European Commission JRC and Google'],
      ['Period', 'every Landsat view, March 1984 to December 2021'],
      ['Seasonal and permanent', 'months with water in 2021, the last year mapped'],
      ['Resolution', '30 m'],
    ],
    formula: 'share = pixels meeting the test ÷ the parcel’s pixels × 100',
    sources: {
      title: 'Datasets read',
      icon: Database,
      count: (n) => `${n} ${n === 1 ? 'dataset' : 'datasets'}`,
      daily: false,
      note: 'JRC Global Surface Water via Google Earth Engine, listed with the version Earth Engine reported when it was read. Floods shorter than the gap between Landsat passes, or hidden by cloud, can be missed; recent years aren’t included.',
    },
  },
  'flood-s1': {
    title: 'Flooding',
    icon: Umbrella,
    scale: '20 m pixels · every radar pass',
    windowHelp:
      'The dates to check for flooding. Radar sees through cloud, so every Sentinel-1 pass counts, every 6 to 12 days. The same dates in up to five earlier years (from 2017) give the usual level; windows start in 2020 so at least three exist.',
    order: [
      'flood_peak_pct',
      'flood_peak_anomaly_pct',
      'flood_baseline_peak_pct',
      'flood_mean_pct',
      'flood_passes',
      'flood_assessed_pct',
    ],
    summary: (m) =>
      m.flood_peak_pct === undefined
        ? undefined
        : `${m.flood_peak_pct.toFixed(1)}% flooded at peak` +
          (m.flood_peak_anomaly_pct === undefined
            ? ''
            : ` · ${m.flood_peak_anomaly_pct >= 0 ? '+' : '−'}${Math.abs(m.flood_peak_anomaly_pct).toFixed(1)} pp vs usual`),
    inputs: [
      ['Sensor', 'Sentinel-1 C-band radar, VV polarisation, GRD'],
      ['Water test', 'backscatter below the water threshold after a 30 m median'],
      ['Left out', 'permanent water (JRC Global Surface Water) and slopes over 5° (Copernicus DEM)'],
      ['Baseline', 'same calendar window, up to 5 earlier years from 2017, at least 3 counted'],
      ['Resolution', '20 m'],
    ],
    formula: 'peak against usual = window’s peak flooded share − mean peak of the counted earlier years',
    sources: {
      title: 'Radar passes and masks',
      icon: Satellite,
      count: (n) => `${n} ${n === 1 ? 'source' : 'sources'} across the window, baseline years and masks`,
      daily: false,
      note: 'Copernicus Sentinel-1 GRD scenes via Google Earth Engine, for the window and each baseline year, plus the JRC water layer and Copernicus DEM tiles that decided which ground was judged. Water under tall crops or trees, and floods between passes, can be missed; smooth bare ground can read as water.',
    },
  },
  'landcover-dynamic-world': {
    title: 'Land cover',
    icon: Trees,
    scale: '10 m pixels · most common class',
    windowHelp:
      'The dates of imagery to use. Each pixel takes the class it had most often in this range, so a whole season shows what the land is used for, not one day’s clouds or harvest.',
    order: ['crops_pct', 'trees_pct', 'grass_shrub_pct', 'built_pct', 'water_pct', 'bare_pct', 'landcover_valid_pct'],
    summary: (m) =>
      m.crops_pct === undefined
        ? undefined
        : `${m.crops_pct.toFixed(0)}% crops` +
          (m.landcover_valid_pct === undefined ? '' : ` · ${m.landcover_valid_pct.toFixed(0)}% classified`),
    inputs: [
      ['Dataset', 'Dynamic World V1, Google and World Resources Institute'],
      ['Source imagery', 'Sentinel-2 views with at most 35% cloud'],
      ['Composite', 'most common class per pixel in the window'],
      ['Resolution', '10 m'],
    ],
    formula: 'share = pixels of the class ÷ classified pixels × 100',
    sources: {
      title: 'Classified images',
      icon: Satellite,
      count: (n) => `${n} ${n === 1 ? 'image' : 'images'} in the composite`,
      daily: false,
      note: 'Dynamic World V1 land cover from Google and the World Resources Institute, via Google Earth Engine. Each image classifies one Sentinel-2 view; clouds are already removed.',
    },
  },
};

export const methodologyView = (slug: string | undefined) => (slug ? views[slug] : undefined);

// A snapshot's dates: its window, or for soil and terrain the day it was read.
export const windowLabel = (slug: string | undefined, start: string, end: string) =>
  methodologyView(slug)?.windowless ? `Read ${end}` : `${start} → ${end}`;

const genericSources: SourcesView = {
  title: 'Sources',
  icon: Satellite,
  count: (n) => `${n} ${n === 1 ? 'source' : 'sources'}`,
  daily: false,
};

export const sourcesView = (slug: string | undefined) => methodologyView(slug)?.sources ?? genericSources;

// One-line result for tables and notices, e.g. "NDVI 0.742 · 90% clear" or "575 mm · 155% of normal".
export const resultSummary = (slug: string | undefined, measurements: Record<string, number> | undefined) =>
  measurements ? methodologyView(slug)?.summary(measurements) : undefined;

// Measurement slugs in display order: the methodology's own order first, then any others.
export function orderedSlugs(slug: string, measurements: Record<string, number>) {
  const order = methodologyView(slug)?.order ?? [];
  const known = order.filter((s) => s in measurements);
  return [
    ...known,
    ...Object.keys(measurements)
      .filter((s) => !order.includes(s))
      .sort(),
  ];
}

export function formatMeasurement(value: number, unit: string | null | undefined) {
  switch (unit) {
    case null:
    case undefined:
      return value.toFixed(3);
    case '%':
      return `${value.toFixed(1)}%`;
    case 'mm':
      return `${value.toFixed(1)} mm`;
    case 'days':
      return `${Math.round(value)} ${Math.round(value) === 1 ? 'day' : 'days'}`;
    default:
      return `${value.toLocaleString('en-US', { maximumFractionDigits: 2 })} ${unit}`;
  }
}

// Short text per parameter, by name, so a series can be described without knowing its methodology.
const parameterText: Record<string, (v: number) => string> = {
  max_scene_cloud_pct: (v) => `scenes ≤${v}%`,
  cloud_score_threshold: (v) => `clear ≥${v.toFixed(2)}`,
  min_clear_pct: (v) => `coverage ≥${v}%`,
  rainy_day_mm: (v) => `rainy day ≥${v} mm`,
  steep_slope_deg: (v) => `steep >${v}°`,
  frequent_water_pct: (v) => `often wet ≥${v}% of views`,
  water_vv_db: (v) => `water <${v} dB`,
  min_valid_pct: (v) => `classified ≥${v}%`,
};

export const settingsSummary = (parameters: Record<string, number> | undefined) =>
  Object.entries(parameters ?? {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([name, v]) => parameterText[name]?.(v) ?? `${name.replaceAll('_', ' ')} ${v}`)
    .join(' · ');
