-- ============================================================
-- Water history from JRC Global Surface Water
--
-- Where water was seen over the parcel in every Landsat view from
-- March 1984 to the end of 2021: ever, often, for part of 2021 or
-- all of it. Windowless like the land profile: the dataset is fixed,
-- so the snapshot records the day it was read and the dataset's
-- version.
-- ============================================================

INSERT INTO methodologies (
    name, slug, version, description,
    index_type, satellite, bands, cloud_mask,
    composite_method, data_start, windowless
)
VALUES (
    'Water history, JRC Global Surface Water',
    'water-history-jrc',
    '1.0.0',
    'Shares of the parcel''s 30 m pixels where JRC Global Surface Water saw water in Landsat views from March 1984 to December 2021: ever, in at least the frequent water setting''s share of observations, for 1 to 11 months of 2021 (seasonal) and for all 12 (permanent), and how often the average pixel was under water. Floods shorter than the time between Landsat passes, or hidden by cloud, can be missed.',
    'water_history', 'landsat', ARRAY['max_extent', 'occurrence', 'seasonality'], NULL,
    'mean', '1984-03-16', true
);

INSERT INTO measurement_types (name, slug, unit, description)
VALUES
    ('Ever under water',      'water_ever_pct',            '%', 'Share of the parcel where water was seen at least once, 1984-2021.'),
    ('Often under water',     'water_frequent_pct',        '%', 'Share of the parcel under water in at least the frequent water setting''s share of observations, 1984-2021.'),
    ('Seasonal water',        'water_seasonal_pct',        '%', 'Share of the parcel under water for 1 to 11 months of 2021.'),
    ('Permanent water',       'water_permanent_pct',       '%', 'Share of the parcel under water for all 12 months of 2021.'),
    ('Water frequency',       'water_occurrence_mean_pct', '%', 'How often the average spot in the parcel was under water: the mean share of observations with water, 1984-2021.');

INSERT INTO methodology_measurements (methodology_id, measurement_type_id, position)
SELECT m.id, mt.id, x.position
FROM (VALUES
    ('water_ever_pct',            1),
    ('water_frequent_pct',        2),
    ('water_seasonal_pct',        3),
    ('water_permanent_pct',       4),
    ('water_occurrence_mean_pct', 5)
) AS x(measurement, position)
JOIN methodologies m ON m.slug = 'water-history-jrc' AND m.version = '1.0.0'
JOIN measurement_types mt ON mt.slug = x.measurement;

INSERT INTO methodology_parameters (methodology_id, name, label, type, min_value, max_value, default_value)
SELECT m.id, 'frequent_water_pct', 'Frequent water (% of observations)', 'number', 5, 95, 25
FROM methodologies m
WHERE m.slug = 'water-history-jrc' AND m.version = '1.0.0';
