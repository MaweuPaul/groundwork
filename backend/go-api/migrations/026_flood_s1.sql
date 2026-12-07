-- ============================================================
-- Flooding in a window from Sentinel-1 radar
--
-- Radar sees through cloud, so rainy-season floods that optical
-- imagery misses are measured. Each pass's flooded share of the
-- parcel; the window's peak against the same window in up to five
-- earlier years from 2017. Windows start in 2020 so at least three
-- earlier years exist.
-- ============================================================

INSERT INTO methodologies (
    name, slug, version, description,
    index_type, satellite, bands, cloud_mask,
    composite_method, data_start
)
VALUES (
    'Flooding, Sentinel-1 radar',
    'flood-s1',
    '1.0.0',
    'On each day Sentinel-1 passed over the parcel in the window, the share of the parcel''s 20 m pixels whose VV radar backscatter, after a 30 m median against speckle, is below the water threshold: open water. Ground that can''t be judged is left out: permanent water in JRC Global Surface Water (all 12 months of 2021) and slopes over 5° from Copernicus DEM, where radar shadow also looks like water. A pass counts if it covers at least half the judged ground. The window''s peak is compared with the mean peak of the same calendar window in up to five earlier years from 2017; a year counts with at least 2 passes, and at least 3 years must count. Water under tall crops or trees, and short floods between passes, can be missed; smooth bare ground can read as water.',
    'flood', 'sentinel-1', ARRAY['VV'], NULL,
    'per_pass', '2020-01-01'
);

INSERT INTO measurement_types (name, slug, unit, description)
VALUES
    ('Peak flooding',          'flood_peak_pct',          '%',      'The largest share of the judged parcel under open water in any one pass in the window.'),
    ('Mean flooding',          'flood_mean_pct',          '%',      'The share of the judged parcel under open water, averaged over the window''s passes.'),
    ('Usual peak flooding',    'flood_baseline_peak_pct', '%',      'The peak flooded share in the same calendar window, averaged over the earlier years that counted.'),
    ('Peak against usual',     'flood_peak_anomaly_pct',  'pp',     'Peak flooding minus usual peak flooding, in percentage points; above 0 is more flooding than usual.'),
    ('Radar passes',           'flood_passes',            'passes', 'Sentinel-1 passes in the window that covered at least half the judged parcel.'),
    ('Judged ground',          'flood_assessed_pct',      '%',      'Share of the parcel judged for flooding: not permanent water and not steeper than 5°.');

INSERT INTO methodology_measurements (methodology_id, measurement_type_id, position)
SELECT m.id, mt.id, x.position
FROM (VALUES
    ('flood_peak_pct',          1),
    ('flood_mean_pct',          2),
    ('flood_baseline_peak_pct', 3),
    ('flood_peak_anomaly_pct',  4),
    ('flood_passes',            5),
    ('flood_assessed_pct',      6)
) AS x(measurement, position)
JOIN methodologies m ON m.slug = 'flood-s1' AND m.version = '1.0.0'
JOIN measurement_types mt ON mt.slug = x.measurement;

INSERT INTO methodology_parameters (methodology_id, name, label, type, min_value, max_value, default_value)
SELECT m.id, 'water_vv_db', 'Water threshold (VV, dB)', 'number', -24, -12, -18
FROM methodologies m
WHERE m.slug = 'flood-s1' AND m.version = '1.0.0';
